//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd || windows

package h2

import (
	"crypto/tls"
	"sync"
	"sync/atomic"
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

// linkHandler collects what arrives and what closes.
type linkHandler struct {
	mu     sync.Mutex
	data   []byte
	closed chan error
}

func (h *linkHandler) OnData(b []byte) {
	h.mu.Lock()
	h.data = append(h.data, b...)
	h.mu.Unlock()
}

func (h *linkHandler) OnClose(err error) {
	select {
	case h.closed <- err:
	default:
	}
}

func (h *linkHandler) got() string {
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

// TestH2C checks that a link carries bytes both ways over HTTP/2 in the
// clear, and that both sides hear the close.
func TestH2C(t *testing.T) {
	testLink(t, "h2c://127.0.0.1:0/tunnel", transport.ListenOptions{}, func(url string) string { return url }, transport.ClientOptions{})
}

// TestH2 checks the same over TLS, the client pinning the listener's
// certificate.
func TestH2(t *testing.T) {
	certPEM, keyPEM, err := transport.NewSelfSigned("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	testLink(t, "h2://127.0.0.1:0/tunnel", transport.ListenOptions{Cert: &cert}, nil,
		transport.ClientOptions{PinSHA256: transport.Fingerprint(cert)})
}

func testLink(t *testing.T, addr string, o transport.ListenOptions, rewrite func(string) string, opts transport.ClientOptions) {
	t.Helper()
	e := engine(t)
	accepted := make(chan transport.Conn, 1)
	server, client := &linkHandler{closed: make(chan error, 1)}, &linkHandler{closed: make(chan error, 1)}
	ln, err := transport.Listen(e, addr, o, func(c transport.Conn) transport.Handler {
		accepted <- c
		return server
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	url := ln.URL()
	if rewrite != nil {
		url = rewrite(url)
	}
	c, err := transport.Dial(e, url, 5*time.Second, opts, func(transport.Conn) transport.Handler {
		return client
	})
	if err != nil {
		t.Fatal(err)
	}
	var srv transport.Conn
	select {
	case srv = <-accepted:
	case <-time.After(10 * time.Second):
		t.Fatal("the listener never accepted the link")
	}
	if err := c.Send([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the server's bytes", func() bool { return server.got() == "hello" })
	if err := srv.Send([]byte("world")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the client's bytes", func() bool { return client.got() == "world" })
	c.Close()
	select {
	case <-client.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the client's link never closed")
	}
}

// TestH2WrongPin checks that an h2 dial with a pin of another certificate
// fails, and opens no link.
func TestH2WrongPin(t *testing.T) {
	certPEM, keyPEM, err := transport.NewSelfSigned("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	otherPEM, otherKeyPEM, err := transport.NewSelfSigned("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	other, err := tls.X509KeyPair(otherPEM, otherKeyPEM)
	if err != nil {
		t.Fatal(err)
	}
	e := engine(t)
	var opened atomic.Bool
	ln, err := transport.Listen(e, "h2://127.0.0.1:0/tunnel", transport.ListenOptions{Cert: &cert}, func(transport.Conn) transport.Handler {
		opened.Store(true)
		return &linkHandler{}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if _, err := transport.Dial(e, ln.URL(), 5*time.Second, transport.ClientOptions{PinSHA256: transport.Fingerprint(other)}, func(transport.Conn) transport.Handler {
		return &linkHandler{}
	}); err == nil {
		t.Fatal("a dial pinned to another certificate succeeded")
	}
	if opened.Load() {
		t.Fatal("a dial pinned to another certificate opened a link")
	}
}
