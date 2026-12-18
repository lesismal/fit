package listener

import (
	"fmt"
	"io"
	"net"
	stdhttp "net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/lesismal/fit/handler/static"
	"github.com/lesismal/fit/runtime"
)

func TestHeaderLimit(t *testing.T) {
	_, s := start(t, `{"listeners": [{"name": "web", "address": "127.0.0.1:0"}],
  "limits": {"max_header_bytes": 4096},
  "routes": [{"handler": {"module": "respond", "params": {"body": "ok"}}}]}`)
	addr := s.Addrs()[0].Addr.String()
	for _, tt := range []struct {
		size   int
		status int
	}{{1000, 200}, {8000, 431}} {
		req, _ := stdhttp.NewRequest("GET", "http://"+addr+"/", nil)
		req.Header.Set("X-Big", strings.Repeat("a", tt.size))
		resp, err := client(false).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tt.status {
			t.Errorf("a %d-byte field: %d, want %d", tt.size, resp.StatusCode, tt.status)
		}
	}
}

func TestBodyLimit(t *testing.T) {
	// max_body_bytes, written without max_streamed_body_bytes, bounds a body
	// read whole and, past the stream threshold, one that streams, as it did
	// before streamed bodies had their own limit: both are refused with 413
	// when they declare a length past it.
	_, s := start(t, `{"listeners": [{"name": "web", "address": "127.0.0.1:0", "protocols": ["http/1.1", "h2c"]}],
  "limits": {"max_body_bytes": 100000},
  "routes": [{"handler": {"module": "respond", "params": {"body": "ok"}}}]}`)
	addr := s.Addrs()[0].Addr.String()
	for _, h2c := range []bool{false, true} {
		for _, tt := range []struct {
			size   int
			status int
		}{{1000, 200}, {90000, 200}, {150000, 413}} {
			resp, err := client(h2c).Post("http://"+addr+"/", "text/plain", strings.NewReader(strings.Repeat("b", tt.size)))
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != tt.status {
				t.Errorf("h2c=%v, a %d-byte body: %d, want %d", h2c, tt.size, resp.StatusCode, tt.status)
			}
		}
	}
}

// TestStreamedBodyLimit gives a streamed body its own bound: past the
// stream threshold a body is bounded by max_streamed_body_bytes, not by
// max_body_bytes, whether it declares a length or comes chunked.
func TestStreamedBodyLimit(t *testing.T) {
	_, s := start(t, `{"listeners": [{"name": "web", "address": "127.0.0.1:0", "protocols": ["http/1.1", "h2c"]}],
  "limits": {"max_body_bytes": 100000, "max_streamed_body_bytes": 200000},
  "routes": [{"handler": {"module": "respond", "params": {"body": "ok"}}}]}`)
	addr := s.Addrs()[0].Addr.String()
	for _, h2c := range []bool{false, true} {
		for _, tt := range []struct {
			size    int
			chunked string
			status  int
		}{{1000, "", 200}, {150000, "", 200}, {150000, "32 KiB", 200}, {150000, "one", 200}, {250000, "", 413}} {
			// A reader of no known length makes the client send it chunked,
			// or without a content-length over HTTP/2: one with Read alone is
			// copied 32 KiB at a time, a chunk each, as a client sends a file,
			// and an io.MultiReader is written whole, one chunk past
			// max_body_bytes (fib's A110).
			var body io.Reader = strings.NewReader(strings.Repeat("b", tt.size))
			switch tt.chunked {
			case "32 KiB":
				body = struct{ io.Reader }{body}
			case "one":
				body = io.MultiReader(body)
			}
			resp, err := client(h2c).Post("http://"+addr+"/", "text/plain", body)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != tt.status {
				t.Errorf("h2c=%v, a %d-byte body, chunked %q: %d, want %d", h2c, tt.size, tt.chunked, resp.StatusCode, tt.status)
			}
		}
	}
}

// TestBindingSameStreamedBodyLimit: a binding's handlers were made with its
// streamed body limit, so a reload that changes the limit binds the listener
// anew rather than keeping handlers that go by the old one.
func TestBindingSameStreamedBodyLimit(t *testing.T) {
	l := &runtime.Listener{Name: "web", Address: "127.0.0.1:0", Protocols: []string{"http/1.1"}, MaxStreamedBodyBytes: 1 << 30}
	b := &binding{index: -1, udpIndex: -1, name: l.Name, address: l.Address, protocols: l.Protocols, maxStreamedBodyBytes: 1 << 30}
	if !b.same(l) {
		t.Fatal("a binding does not serve the listener it was made for")
	}
	changed := *l
	changed.MaxStreamedBodyBytes = 2 << 30
	if b.same(&changed) {
		t.Fatal("a binding serves a listener with another max_streamed_body_bytes: a reload would keep the old limit")
	}
}

// TestPendingBytesBudget reaches max_pending_bytes: a client that asks for
// more than the budget and reads none of it leaves that much queued, and fib
// pauses reads for the budget; once the client reads, the budget frees and
// another request is served.
func TestPendingBytesBudget(t *testing.T) {
	const budget = 1 << 20
	root := t.TempDir()
	// Cached, so it goes out whole, queued on the connection rather than sent
	// as the client reads; and far more than the kernel's socket buffers
	// take, so that most of it waits in fib.
	if err := os.WriteFile(filepath.Join(root, "big.bin"), make([]byte, 16<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "small.txt"), []byte("small"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, s := start(t, fmt.Sprintf(`{"listeners": [{"name": "web", "address": "127.0.0.1:0"}],
  "limits": {"max_pending_bytes": %d},
  "routes": [{"handler": {"module": "static", "params": {"root": %q, "max_file_bytes": 33554432}}}]}`, budget, root))
	addr := s.Addrs()[0].Addr.String()

	hog, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer hog.Close()
	// Two requests: the second is read in a round after the first's reply
	// has spent the budget, which pauses that round's connection.
	_, _ = io.WriteString(hog, "GET /big.bin HTTP/1.1\r\nHost: x\r\n\r\n")
	time.Sleep(200 * time.Millisecond)
	_, _ = io.WriteString(hog, "GET /small.txt HTTP/1.1\r\nHost: x\r\n\r\n")

	deadline := time.Now().Add(5 * time.Second)
	for {
		st := s.Stats()
		if st.PendingBytes >= budget && st.ReadsPausedByBudget > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the budget was not reached: %d bytes pending, %d pauses by budget", st.PendingBytes, st.ReadsPausedByBudget)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// The hog reads what it was sent: the budget frees, and both its
	// replies and another client's request go through.
	done := make(chan int64, 1)
	go func() {
		n, _ := io.Copy(io.Discard, hog)
		done <- n
	}()
	c := client(false)
	c.Timeout = 10 * time.Second
	resp, err := c.Get("http://" + addr + "/small.txt")
	if err != nil {
		t.Fatalf("another request once the budget freed: %v", err)
	}
	resp.Body.Close()
	hog.SetReadDeadline(time.Now().Add(3 * time.Second))
	if n := <-done; n < 16<<20 {
		t.Fatalf("the hog got %d bytes", n)
	}
}

// TestConnLimit reaches max_conns: with three connections open across two
// listeners, a fourth is closed as soon as it is accepted, and counted; once
// one of the three closes, a new one is served.
func TestConnLimit(t *testing.T) {
	_, s := start(t, `{"listeners": [{"name": "a", "address": "127.0.0.1:0"}, {"name": "b", "address": "127.0.0.1:0"}],
  "limits": {"max_conns": 3},
  "routes": [{"listeners": ["a", "b"], "handler": {"module": "respond", "params": {"body": "ok"}}}]}`)
	addrs := []string{s.Addrs()[0].Addr.String(), s.Addrs()[1].Addr.String()}
	// get sends a request on conn and reports whether it was answered.
	get := func(conn net.Conn) bool {
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			return false
		}
		buf := make([]byte, 512)
		n, _ := conn.Read(buf)
		return strings.HasPrefix(string(buf[:n]), "HTTP/1.1 200")
	}
	var open []net.Conn
	for i := range 3 {
		conn, err := net.Dial("tcp", addrs[i%2])
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if !get(conn) {
			t.Fatalf("connection %d was not served", i)
		}
		open = append(open, conn)
	}
	extra, err := net.Dial("tcp", addrs[1])
	if err != nil {
		t.Fatal(err)
	}
	defer extra.Close()
	if get(extra) {
		t.Fatal("a fourth connection was served past max_conns 3")
	}
	if st := s.Stats(); st.ConnsRefused == 0 || st.OpenConns != 3 {
		t.Fatalf("stats: %d open, %d refused", st.OpenConns, st.ConnsRefused)
	}
	open[0].Close()
	deadline := time.Now().Add(5 * time.Second)
	for s.Stats().OpenConns > 2 {
		if time.Now().After(deadline) {
			t.Fatalf("%d connections still counted open", s.Stats().OpenConns)
		}
		time.Sleep(10 * time.Millisecond)
	}
	again, err := net.Dial("tcp", addrs[0])
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if !get(again) {
		t.Fatal("a connection after one closed was not served")
	}
}

// The chunk count limit reaches the fib HTTP config and makes a binding
// stale when a reload changes it.
func TestListenerMaxChunks(t *testing.T) {
	l := &runtime.Listener{Name: "web", Address: "127.0.0.1:0", Protocols: []string{"http/1.1"}, MaxChunks: 64}
	if got := httpConfig(l).MaxChunks; got != 64 {
		t.Fatalf("httpConfig MaxChunks = %d, want 64", got)
	}
	b := &binding{index: -1, udpIndex: -1, name: l.Name, address: l.Address, protocols: l.Protocols, maxChunks: 64}
	if !b.same(l) {
		t.Fatal("a binding does not serve the listener it was made for")
	}
	changed := *l
	changed.MaxChunks = 65
	if b.same(&changed) {
		t.Fatal("a binding serves a listener with another max_chunks")
	}
}

// The HTTP/2 stream and reset bounds reach fib's HTTP config and make a
// binding stale when a reload changes them.
func TestListenerHTTP2Limits(t *testing.T) {
	l := &runtime.Listener{Name: "web", Address: "127.0.0.1:0", Protocols: []string{"h2c"}, MaxHTTP2Streams: 32, HTTP2StreamResetBurst: 100, HTTP2StreamResetRate: 10}
	c := httpConfig(l)
	if c.MaxConcurrentStreams != 32 || c.StreamResetBurst != 100 || c.StreamResetRate != 10 {
		t.Fatalf("httpConfig HTTP/2 limits = %d/%d/%d", c.MaxConcurrentStreams, c.StreamResetBurst, c.StreamResetRate)
	}
	b := &binding{index: -1, udpIndex: -1, name: l.Name, address: l.Address, protocols: l.Protocols,
		maxHTTP2Streams: 32, streamResetBurst: 100, streamResetRate: 10}
	if !b.same(l) {
		t.Fatal("a binding does not serve the listener it was made for")
	}
	changed := *l
	changed.MaxHTTP2Streams = 33
	if b.same(&changed) {
		t.Fatal("a binding serves a listener with another max_http2_streams")
	}
}
