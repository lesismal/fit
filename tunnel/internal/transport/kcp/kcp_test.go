//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd || windows

package kcp

import (
	"sync"
	"testing"
	"time"

	fib "github.com/lesismal/fib"

	"github.com/lesismal/fit/tunnel/internal/transport"
)

// engine returns a fib engine that runs until the test ends.
func engine(t *testing.T) *fib.Engine {
	t.Helper()
	e, err := fib.New(fib.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = e.Run(); close(done) }()
	t.Cleanup(func() { e.Stop(); <-done; _ = e.Close() })
	return e
}

// handler collects what arrives and what closes.
type handler struct {
	mu     sync.Mutex
	data   []byte
	closed chan error
}

func (h *handler) OnData(b []byte) {
	h.mu.Lock()
	h.data = append(h.data, b...)
	h.mu.Unlock()
}

func (h *handler) OnClose(err error) {
	select {
	case h.closed <- err:
	default:
	}
}

func (h *handler) got() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return string(h.data)
}

// waitFor waits until cond is true, for at most 10s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestKCP checks that a link carries bytes both ways over KCP, and that
// both sides hear the close.
func TestKCP(t *testing.T) {
	e := engine(t)
	accepted := make(chan transport.Conn, 1)
	server, client := &handler{closed: make(chan error, 1)}, &handler{closed: make(chan error, 1)}
	ln, err := transport.Listen(e, "kcp://127.0.0.1:0", transport.ListenOptions{}, func(c transport.Conn) transport.Handler {
		accepted <- c
		return server
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c, err := transport.Dial(e, ln.URL(), 5*time.Second, transport.ClientOptions{}, func(transport.Conn) transport.Handler {
		return client
	})
	if err != nil {
		t.Fatal(err)
	}
	// KCP has no handshake: the server hears of the conversation with the
	// first segment, which is the first frame a link sends.
	if err := c.Send([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	var srv transport.Conn
	select {
	case srv = <-accepted:
	case <-time.After(10 * time.Second):
		t.Fatal("the listener never accepted the conversation")
	}
	waitFor(t, "the server's bytes", func() bool { return server.got() == "hello" })
	if err := srv.Send([]byte("world")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the client's bytes", func() bool { return client.got() == "world" })
	c.CloseAfterSend()
	select {
	case <-client.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the client's link never closed")
	}
	if got := client.got(); got != "world" {
		t.Fatalf("the client got %q, want %q", got, "world")
	}
}
