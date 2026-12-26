// Package wsframe is a small RFC 6455 WebSocket, client and server: text messages (fragments
// joined), ping/pong, close, at most Max bytes a message. Clients mask what they send and servers
// require it, as the RFC says. Standard library only (ADR 0018).
package wsframe

import (
	"bufio"
	"bytes"
	"compress/flate"
	"context"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6455 handshake requires SHA-1
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Max is the largest message either side reads.
const Max = 1 << 20

const guid = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// Opcodes.
const (
	OpText  = 0x1
	OpClose = 0x8
	OpPing  = 0x9
	OpPong  = 0xA
)

// Close codes this package sends.
const (
	CloseNormal   = 1000
	ClosePolicy   = 1008
	CloseTooBig   = 1009
	CloseTryLater = 1013
)

var (
	// ErrClosed is returned by Read after the peer's close frame.
	ErrClosed = errors.New("websocket closed")
	// ErrTooBig is returned by Read for a message over Max.
	ErrTooBig = errors.New("websocket message too large")
)

// Conn is one WebSocket. Writes are safe from several goroutines; Read is for one reader.
type Conn struct {
	c      net.Conn
	br     *bufio.Reader
	server bool
	pack   bool // permessage-deflate was agreed (RFC 7692), each message on its own
	wmu    sync.Mutex
	// OnPong, when set, runs (on the reader) for each pong received.
	OnPong func()
}

func acceptKey(key string) string {
	sum := sha1.Sum([]byte(key + guid)) //nolint:gosec // RFC 6455 accept key
	return base64.StdEncoding.EncodeToString(sum[:])
}

// Dial opens a client connection to a ws:// or wss:// URL; header is added to the handshake.
func Dial(ctx context.Context, u *url.URL, header http.Header) (*Conn, error) {
	return DialVia(ctx, u, header, nil)
}

// DialVia is Dial with dial opening the ws:// connection (a Unix socket, say); nil dials TCP.
func DialVia(ctx context.Context, u *url.URL, header http.Header, dial func(ctx context.Context, network, addr string) (net.Conn, error)) (*Conn, error) {
	host := u.Host
	if u.Port() == "" {
		if u.Scheme == "wss" {
			host += ":443"
		} else {
			host += ":80"
		}
	}
	d := &net.Dialer{Timeout: 15 * time.Second}
	if dial == nil {
		dial = d.DialContext
	}
	var c net.Conn
	var err error
	if u.Scheme == "wss" {
		c, err = (&tls.Dialer{NetDialer: d, Config: &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", host)
	} else {
		c, err = dial(ctx, "tcp", host)
	}
	if err != nil {
		return nil, err
	}
	k := make([]byte, 16)
	_, _ = rand.Read(k)
	key := base64.StdEncoding.EncodeToString(k)
	var b strings.Builder
	b.WriteString("GET " + u.RequestURI() + " HTTP/1.1\r\nHost: " + u.Host + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\nSec-WebSocket-Version: 13\r\n")
	for name, vs := range header {
		for _, v := range vs {
			b.WriteString(name + ": " + v + "\r\n")
		}
	}
	b.WriteString("\r\n")
	if dl, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(dl)
	} else {
		_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	}
	if _, err := io.WriteString(c, b.String()); err != nil {
		c.Close()
		return nil, err
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: "GET"})
	if err != nil {
		c.Close()
		return nil, err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Accept") != acceptKey(key) {
		c.Close()
		return nil, errors.New("websocket handshake refused: HTTP " + resp.Status)
	}
	_ = c.SetDeadline(time.Time{})
	return &Conn{c: c, br: br}, nil
}

// Accept upgrades a server request. On failure it has already written the HTTP error.
func Accept(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if r.Method != http.MethodGet || !headerHas(r.Header, "Connection", "upgrade") || !headerHas(r.Header, "Upgrade", "websocket") || key == "" {
		http.Error(w, "websocket upgrade required", http.StatusUpgradeRequired)
		return nil, errors.New("websocket: not an upgrade")
	}
	if r.Header.Get("Sec-WebSocket-Version") != "13" {
		w.Header().Set("Sec-WebSocket-Version", "13")
		http.Error(w, "websocket version 13 only", http.StatusUpgradeRequired)
		return nil, errors.New("websocket: bad version")
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "websocket not supported here", http.StatusInternalServerError)
		return nil, errors.New("websocket: no hijacker")
	}
	c, brw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Time{})
	ext := ""
	pack := offersDeflate(r.Header)
	if pack {
		ext = "Sec-WebSocket-Extensions: permessage-deflate; server_no_context_takeover; client_no_context_takeover\r\n"
	}
	resp := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" + ext + "Sec-WebSocket-Accept: " + acceptKey(key) + "\r\n\r\n"
	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(c, resp); err != nil {
		c.Close()
		return nil, err
	}
	return &Conn{c: c, br: brw.Reader, server: true, pack: pack}, nil
}

// offersDeflate reports whether the client offers permessage-deflate in a form this package answers:
// with no limit on the server's window, which compress/flate cannot make smaller.
func offersDeflate(h http.Header) bool {
	for _, v := range h.Values("Sec-WebSocket-Extensions") {
		for offer := range strings.SplitSeq(v, ",") {
			name, params, _ := strings.Cut(offer, ";")
			if strings.EqualFold(strings.TrimSpace(name), "permessage-deflate") && !strings.Contains(strings.ToLower(params), "server_max_window_bits") {
				return true
			}
		}
	}
	return false
}

// packFrom is the smallest message worth compressing.
const packFrom = 1 << 10

// deflateTail ends each compressed message on the wire's behalf: the sender leaves it out.
var deflateTail = []byte{0, 0, 0xff, 0xff}

var deflaters = sync.Pool{New: func() any { zw, _ := flate.NewWriter(nil, flate.BestSpeed); return zw }}

func deflated(p []byte) []byte {
	var b bytes.Buffer
	zw := deflaters.Get().(*flate.Writer)
	defer deflaters.Put(zw)
	zw.Reset(&b)
	_, _ = zw.Write(p)
	_ = zw.Flush()
	return bytes.TrimSuffix(b.Bytes(), deflateTail)
}

func inflated(p []byte) ([]byte, error) {
	zr := flate.NewReader(io.MultiReader(bytes.NewReader(p), bytes.NewReader(deflateTail), bytes.NewReader([]byte{1, 0, 0, 0xff, 0xff})))
	b, err := io.ReadAll(io.LimitReader(zr, Max+1))
	if err != nil {
		return nil, err
	}
	if len(b) > Max {
		return nil, ErrTooBig
	}
	return b, nil
}

func headerHas(h http.Header, name, token string) bool {
	for _, v := range h.Values(name) {
		for _, p := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(p), token) {
				return true
			}
		}
	}
	return false
}

// Closed is ErrClosed with the code the peer's close frame gave.
type Closed uint16

func (c Closed) Error() string        { return ErrClosed.Error() + " (code " + strconv.Itoa(int(c)) + ")" }
func (c Closed) Is(target error) bool { return target == ErrClosed }

// AppendFrame appends one final frame; mask nil means unmasked (server to client).
func AppendFrame(b []byte, op byte, p []byte, mask []byte) []byte {
	b = append(b, 0x80|op)
	m := byte(0)
	if mask != nil {
		m = 0x80
	}
	switch n := len(p); {
	case n < 126:
		b = append(b, m|byte(n)) //nolint:gosec // n < 126 fits a byte
	case n < 1<<16:
		b = append(b, m|126, byte(n>>8), byte(n)) //nolint:gosec // n < 1<<16 splits into two bytes
	default:
		b = binary.BigEndian.AppendUint64(append(b, m|127), uint64(n)) //nolint:gosec // len is never negative
	}
	if mask == nil {
		return append(b, p...)
	}
	b = append(b, mask...)
	for i, c := range p {
		b = append(b, c^mask[i%4])
	}
	return b
}

// packed marks a frame's first byte: its message is compressed.
const packed = 0x40

func (w *Conn) write(op byte, p []byte) error {
	if w.pack && op == OpText && len(p) >= packFrom {
		op, p = op|packed, deflated(p)
	}
	var mask []byte
	if !w.server {
		mask = make([]byte, 4)
		_, _ = rand.Read(mask)
	}
	b := AppendFrame(make([]byte, 0, len(p)+14), op, p, mask)
	w.wmu.Lock()
	defer w.wmu.Unlock()
	_ = w.c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := w.c.Write(b)
	return err
}

// WriteText sends one text message.
func (w *Conn) WriteText(p []byte) error { return w.write(OpText, p) }

// Ping sends a ping.
func (w *Conn) Ping() error { return w.write(OpPing, nil) }

// CloseWith sends a close frame with code and reason, then closes the connection.
func (w *Conn) CloseWith(code int, reason string) error {
	if len(reason) > 120 {
		reason = reason[:120]
	}
	p := binary.BigEndian.AppendUint16(nil, uint16(code)) //nolint:gosec // close codes fit 16 bits
	_ = w.write(OpClose, append(p, reason...))
	return w.c.Close()
}

// Close closes the connection without a close frame.
func (w *Conn) Close() error { return w.c.Close() }

// Read returns the next text (or binary) message, waiting until deadline (zero: forever).
// Pings are answered and pongs reported to OnPong on the way.
func (w *Conn) Read(deadline time.Time) ([]byte, error) {
	_ = w.c.SetReadDeadline(deadline)
	return readMessage(w.br, w.server, w.pack, func(op byte, p []byte) error {
		switch op {
		case OpClose:
			_ = w.write(OpClose, nil)
			if len(p) >= 2 {
				return Closed(binary.BigEndian.Uint16(p))
			}
			return ErrClosed
		case OpPing:
			return w.write(OpPong, p)
		case OpPong:
			if w.OnPong != nil {
				w.OnPong()
			}
		}
		return nil
	})
}

// ReadMessage reads frames from r until one whole data message. masked says whether frames
// must be masked (the server side) or must not be (the client side). Control frames go to ctl;
// an error from ctl ends the read.
func ReadMessage(r io.Reader, masked bool, ctl func(op byte, p []byte) error) ([]byte, error) {
	return readMessage(r, masked, false, ctl)
}

// readMessage is ReadMessage that also takes a compressed message when pack was agreed.
func readMessage(r io.Reader, masked, pack bool, ctl func(op byte, p []byte) error) ([]byte, error) {
	var msg []byte
	squeezed := false
	for {
		var h [2]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return nil, err
		}
		fin, op := h[0]&0x80 != 0, h[0]&0x0f
		first := pack && (op == 0x1 || op == 0x2)
		if h[0]&0x30 != 0 || h[0]&packed != 0 && !first {
			return nil, errors.New("websocket: reserved bits set")
		}
		if first {
			squeezed = h[0]&packed != 0
		}
		n := uint64(h[1] & 0x7f)
		switch n {
		case 126:
			var e [2]byte
			if _, err := io.ReadFull(r, e[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(e[:]))
		case 127:
			var e [8]byte
			if _, err := io.ReadFull(r, e[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(e[:])
		}
		if (h[1]&0x80 != 0) != masked {
			if masked {
				return nil, errors.New("websocket: unmasked client frame")
			}
			return nil, errors.New("websocket: masked server frame")
		}
		var mask [4]byte
		if masked {
			if _, err := io.ReadFull(r, mask[:]); err != nil {
				return nil, err
			}
		}
		if op >= 0x8 && (n > 125 || !fin) {
			return nil, errors.New("websocket: bad control frame")
		}
		if op == 0x0 && msg == nil {
			return nil, errors.New("websocket: bad fragment")
		}
		if n > Max || uint64(len(msg))+n > Max {
			return nil, ErrTooBig
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(r, p); err != nil {
			return nil, err
		}
		if masked {
			for i := range p {
				p[i] ^= mask[i%4]
			}
		}
		switch op {
		case OpClose, OpPing, OpPong:
			if err := ctl(op, p); err != nil {
				return nil, err
			}
		case 0x0, 0x1, 0x2:
			if op != 0x0 && msg != nil {
				return nil, errors.New("websocket: bad fragment")
			}
			msg = append(msg, p...)
			if msg == nil {
				msg = []byte{}
			}
			if fin && squeezed {
				return inflated(msg)
			}
			if fin {
				return msg, nil
			}
		default:
			return nil, errors.New("websocket: bad frame")
		}
	}
}
