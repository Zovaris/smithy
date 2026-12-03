//go:build harness

package api

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestReadsRideOutADaemonRestart(t *testing.T) {
	t.Parallel()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			c, _, _ := w.(http.Hijacker).Hijack()
			c.Close()
			return
		}
		w.Write([]byte(`{"settings":[{"key":"ui.theme","value":"steel"}]}`))
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL}
	s, err := c.Settings(context.Background())
	if err != nil || len(s.Settings) != 1 {
		t.Fatalf("a dropped connection fails the read: %v %+v", err, s)
	}
}

func TestReadsWaitForAListenerComingBack(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	go func() {
		time.Sleep(400 * time.Millisecond)
		l, err := net.Listen("tcp", addr)
		if err != nil {
			return
		}
		http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"settings":[]}`)) }))
	}()
	c := &Client{Base: "http://" + addr}
	if _, err := c.Settings(context.Background()); err != nil {
		t.Fatalf("a restarting daemon fails the read: %v", err)
	}
}

func TestWritesAreNotRetried(t *testing.T) {
	t.Parallel()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		c, _, _ := w.(http.Hijacker).Hijack()
		c.Close()
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL}
	if err := c.SetSetting(context.Background(), "ui.theme", "frost"); err == nil || n.Load() != 1 {
		t.Fatalf("a write was sent %d times (err %v)", n.Load(), err)
	}
}
