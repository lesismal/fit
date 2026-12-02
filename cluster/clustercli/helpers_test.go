package clustercli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lesismal/fit/cli"
)

// The helpers of package cli's tests that these use.

func runFit(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = cli.Main(args, &out, &errOut)
	return code, plain(out.String()), plain(errOut.String())
}

// syncBuf is an output fit writes to from several goroutines, which a test
// waits on.
type syncBuf struct {
	mu   sync.Mutex
	b    bytes.Buffer
	wake chan struct{} // closed at each write
}

func newSyncBuf() *syncBuf { return &syncBuf{wake: make(chan struct{})} }

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.b.WriteString(plain(string(p)))
	close(s.wake)
	s.wake = make(chan struct{})
	return len(p), nil
}

// logLine is a line of fit's log in its default format, line: the time, the
// level, the message and its logger.
var logLine = regexp.MustCompile(`(?m)^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d\.\d{3} (?:DEBUG|INFO|WARN|ERROR) +(.*?) logger=[a-z_]+`)

// plain turns the lines of fit's log in s into "fit: " and their messages,
// with what follows the logger's name, so that a test can look for what fit
// says whatever time and level it says it at.
func plain(s string) string { return logLine.ReplaceAllString(s, "fit: $1") }

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// waitFor waits until the output holds want n times or more, and returns it.
func (s *syncBuf) waitFor(t *testing.T, want string, n int) string {
	t.Helper()
	return s.waitUntil(t, fmt.Sprintf("%d of %q", n, want), func(out string) bool { return strings.Count(out, want) >= n })
}

// waitUntil waits until ok says the output is what is waited for, and
// returns it.
func (s *syncBuf) waitUntil(t *testing.T, what string, ok func(string) bool) string {
	t.Helper()
	timeout := time.NewTimer(30 * time.Second)
	defer timeout.Stop()
	for {
		s.mu.Lock()
		out, wake := s.b.String(), s.wake
		s.mu.Unlock()
		if ok(out) {
			return out
		}
		select {
		case <-wake:
		case <-timeout.C:
			t.Fatalf("waiting for %s in %q", what, out)
		}
	}
}

// served is a fit serve runs in the background.
type served struct {
	out, err *syncBuf
	reload   chan struct{}
	cancel   context.CancelFunc
	done     chan int
}

func startServe(t *testing.T, args ...string) *served {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	s := &served{out: newSyncBuf(), err: newSyncBuf(), reload: make(chan struct{}), cancel: cancel, done: make(chan int, 1)}
	go func() { s.done <- cli.Serve(ctx, s.reload, args, s.out, s.err) }()
	t.Cleanup(func() {
		cancel()
		<-s.done
	})
	return s
}

// stop stops fit and returns its exit code.
func (s *served) stop(t *testing.T) int {
	t.Helper()
	s.cancel()
	select {
	case code := <-s.done:
		s.done <- code // for the cleanup
		return code
	case <-time.After(60 * time.Second):
		t.Fatalf("fit did not stop: %q %q", s.out.String(), s.err.String())
		return 0
	}
}

// js quotes s as a JSON string.
func js(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

var (
	listenerRE = regexp.MustCompile(`fit: listener "[^"]+" on (\S+) `)
	adminRE    = regexp.MustCompile(`fit: admin API on (\S+)\n`)
	consoleRE  = regexp.MustCompile(`console on (http\S+)`)
)

func get(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return string(body)
}
