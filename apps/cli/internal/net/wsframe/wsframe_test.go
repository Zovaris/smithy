package wsframe

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func echo(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") != "yes" {
			http.Error(w, "header", 400)
			return
		}
		c, err := Accept(w, r)
		if err != nil {
			return
		}
		defer c.Close()
		for {
			b, err := c.Read(time.Time{})
			if err != nil {
				if errors.Is(err, ErrTooBig) {
					_ = c.CloseWith(CloseTooBig, "too big")
				}
				return
			}
			_ = c.WriteText(b)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func dial(t *testing.T, srv *httptest.Server) *Conn {
	u, _ := url.Parse(strings.Replace(srv.URL, "http", "ws", 1))
	c, err := Dial(context.Background(), u, http.Header{"X-Test": {"yes"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestEchoSizes(t *testing.T) {
	t.Parallel()
	c := dial(t, echo(t))
	pongs := 0
	c.OnPong = func() { pongs++ }
	for _, n := range []int{0, 1, 125, 126, 65535, 65536, Max} {
		p := bytes.Repeat([]byte{'a'}, n)
		if err := c.WriteText(p); err != nil {
			t.Fatal(err)
		}
		if err := c.Ping(); err != nil {
			t.Fatal(err)
		}
		got, err := c.Read(time.Now().Add(5 * time.Second))
		if err != nil || !bytes.Equal(got, p) {
			t.Fatalf("n=%d: %d bytes, %v", n, len(got), err)
		}
	}
	if pongs == 0 {
		t.Fatal("no pong reported")
	}
}

func TestTooBigClosed(t *testing.T) {
	t.Parallel()
	c := dial(t, echo(t))
	_ = c.WriteText(make([]byte, Max+1))
	if _, err := c.Read(time.Now().Add(5 * time.Second)); !errors.Is(err, ErrClosed) {
		t.Fatalf("want close, got %v", err)
	} else if code := Closed(0); errors.As(err, &code) && !strings.Contains(err.Error(), strconv.Itoa(int(code))) {
		t.Fatalf("the close code is lost: %v", err)
	}
}

func TestHandshakeRefused(t *testing.T) {
	t.Parallel()
	srv := echo(t)
	u, _ := url.Parse(strings.Replace(srv.URL, "http", "ws", 1))
	if _, err := Dial(context.Background(), u, nil); err == nil {
		t.Fatal("dial without header succeeded")
	}
}

func TestServerRejectsUnmasked(t *testing.T) {
	t.Parallel()
	f := AppendFrame(nil, OpText, []byte("hi"), nil)
	if _, err := ReadMessage(bytes.NewReader(f), true, nil); err == nil {
		t.Fatal("unmasked client frame accepted")
	}
	f = AppendFrame(nil, OpText, []byte("hi"), []byte{1, 2, 3, 4})
	if _, err := ReadMessage(bytes.NewReader(f), false, nil); err == nil {
		t.Fatal("masked server frame accepted")
	}
	got, err := ReadMessage(bytes.NewReader(f), true, nil)
	if err != nil || string(got) != "hi" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestFragments(t *testing.T) {
	t.Parallel()
	m := []byte{9, 8, 7, 6}
	var b []byte
	b = append(b, AppendFrame(nil, OpText, []byte("ab"), m)...)
	b[0] &^= 0x80
	ping := AppendFrame(nil, OpPing, []byte("p"), m)
	b = append(b, ping...)
	cont := AppendFrame(nil, 0x0, []byte("cd"), m)
	b = append(b, cont...)
	var ctl []byte
	got, err := ReadMessage(bytes.NewReader(b), true, func(op byte, p []byte) error { ctl = append(ctl, op); return nil })
	if err != nil || string(got) != "abcd" || len(ctl) != 1 || ctl[0] != OpPing {
		t.Fatalf("%q %v %v", got, ctl, err)
	}
}

// A browser offers permessage-deflate: large messages then travel compressed both ways, small ones
// as they are, and one that opens to more than Max is refused.
func TestDeflate(t *testing.T) {
	t.Parallel()
	srv := echo(t)
	u, _ := url.Parse(strings.Replace(srv.URL, "http", "ws", 1))
	c, err := Dial(context.Background(), u, http.Header{"X-Test": {"yes"}, "Sec-WebSocket-Extensions": {"permessage-deflate; client_max_window_bits"}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.pack = true
	for _, n := range []int{2, packFrom, 200 << 10} {
		p := bytes.Repeat([]byte("ab"), n/2)
		if err := c.WriteText(p); err != nil {
			t.Fatal(err)
		}
		if got, err := c.Read(time.Now().Add(5 * time.Second)); err != nil || !bytes.Equal(got, p) {
			t.Fatalf("%d bytes: got %d, %v", n, len(got), err)
		}
	}
	if err := c.WriteText(bytes.Repeat([]byte("a"), Max+1)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(time.Now().Add(5 * time.Second)); !errors.Is(err, ErrClosed) {
		t.Fatalf("a message that opens to more than Max: %v", err)
	}
	if small := deflated(bytes.Repeat([]byte("ab"), 100<<10)); len(small) > 10<<10 {
		t.Fatalf("compressed to %d", len(small))
	}
}

func TestDeflateOffers(t *testing.T) {
	t.Parallel()
	for offer, want := range map[string]bool{"": false, "permessage-deflate": true, "x, permessage-deflate; client_max_window_bits": true,
		"permessage-deflate; server_max_window_bits=10": false, "permessage-deflate; server_max_window_bits=10, permessage-deflate": true} {
		if got := offersDeflate(http.Header{"Sec-Websocket-Extensions": {offer}}); got != want {
			t.Errorf("%q: %v", offer, got)
		}
	}
	if _, err := ReadMessage(bytes.NewReader(AppendFrame(nil, OpText|packed, deflated([]byte("x")), nil)), false, nil); err == nil {
		t.Error("a compressed message nobody agreed on was read")
	}
}

func FuzzReadMessage(f *testing.F) {
	m := []byte{1, 2, 3, 4}
	f.Add(AppendFrame(nil, OpText, []byte("hello"), m), true)
	f.Add(AppendFrame(nil, OpText, bytes.Repeat([]byte("x"), 300), nil), false)
	f.Add(append(AppendFrame(nil, OpPing, nil, m), AppendFrame(nil, OpText, []byte("{}"), m)...), true)
	f.Add([]byte{0x81, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, true)
	f.Add([]byte{0x00, 0x80, 0, 0, 0, 0}, true)
	f.Fuzz(func(t *testing.T, b []byte, masked bool) {
		got, err := ReadMessage(bytes.NewReader(b), masked, func(byte, []byte) error { return nil })
		if err == nil && len(got) > Max {
			t.Fatalf("message over Max: %d", len(got))
		}
		if got, err := readMessage(bytes.NewReader(b), masked, true, func(byte, []byte) error { return nil }); err == nil && len(got) > Max {
			t.Fatalf("compressed message over Max: %d", len(got))
		}
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) && err.Error() == "" {
			t.Fatal("empty error")
		}
	})
}
