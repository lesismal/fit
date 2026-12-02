package webdav

import (
	goruntime "runtime"
	"sync"
	"testing"
	"time"

	stdhttp "net/http"
)

// TestSlowDisk checks a disk that hangs (rule 13's slow upstream): while
// every worker of the pool is held, a request whose work waits for one is
// answered 503 with Retry-After about disk_io_timeout after it came, not
// once the disk answers; and once it does, the requests held are answered.
func TestSlowDisk(t *testing.T) {
	root := t.TempDir()
	// A disk_io_timeout no other test uses, for a pool of this test's own.
	w, err := load(t, `{"root": `+quote(root)+`, "disk_io_timeout": "300ms"}`)
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	t.Cleanup(free)
	w.pool.Hook = func() { <-release }
	c := serve(t, w)
	workers := max(16, 4*goruntime.GOMAXPROCS(0))

	type result struct {
		status     int
		retryAfter string
		took       time.Duration
	}
	results := make(chan result, workers+4)
	for range workers + 4 {
		go func() {
			start := time.Now()
			req, _ := stdhttp.NewRequest("PROPFIND", c.base+"/", nil)
			req.Header.Set("Depth", "0")
			tr := &stdhttp.Transport{DisableKeepAlives: true}
			defer tr.CloseIdleConnections()
			resp, err := (&stdhttp.Client{Transport: tr, Timeout: testTimeout}).Do(req)
			if err != nil {
				results <- result{status: -1}
				return
			}
			_ = resp.Body.Close()
			results <- result{resp.StatusCode, resp.Header.Get("Retry-After"), time.Since(start)}
		}()
	}
	// The first answers are the 503s of the requests past the workers.
	refused := 0
	deadline := time.After(5 * time.Second)
	for refused < 4 {
		select {
		case r := <-results:
			if r.status != 503 || r.retryAfter == "" || r.took > 3*time.Second {
				t.Fatalf("while the disk hangs: %+v, want 503 with Retry-After soon after 300ms", r)
			}
			refused++
		case <-deadline:
			t.Fatalf("%d requests answered 503 while the disk hangs, want 4", refused)
		}
	}
	free()
	for range workers {
		select {
		case r := <-results:
			if r.status != 207 {
				t.Fatalf("once the disk answers: %+v", r)
			}
		case <-time.After(testTimeout):
			t.Fatal("a request held on the disk was not answered once it was free")
		}
	}
	if n := w.share.overloaded.Load(); n != 4 {
		t.Fatalf("overloaded %d, want 4", n)
	}
}
