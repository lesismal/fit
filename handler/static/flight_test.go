package static

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lesismal/fit/internal/filepool"
)

// waitFor polls cond until it holds, failing the test after 2s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); !cond(); {
		if time.Now().After(deadline) {
			t.Fatalf("waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// behindOf is how many requests wait behind name's flight, or -1 when none is
// on its way.
func (f *flights) behindOf(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fl := f.m[name]; fl != nil {
		return len(fl.behind)
	}
	return -1
}

// getAll sends n GETs for target at once and returns their statuses and
// bodies as they come.
func getAll(s *Static, target string, n int) (chan int, chan string) {
	statuses, bodies := make(chan int, n), make(chan string, n)
	for range n {
		go func() {
			got := get(s, "GET", target, nil).Response
			statuses <- got.StatusCode
			bodies <- string(got.Body)
		}()
	}
	return statuses, bodies
}

// The requests for a path that miss at once wait behind the first, so that
// a pool whose queue holds far fewer than them answers them all once the
// first has found the file, where each took a place in the queue before and
// those past it got 503.
func TestFlightSharesTheDisk(t *testing.T) {
	root := tree(t, map[string]string{"a.txt": "aaa"})
	s := mustLoad(t, root, `, "check_interval": "1h", "disk_io": "pool"`)
	s.pool = filepool.New(1, 1, 5*time.Second)
	gate := make(chan struct{})
	var jobs atomic.Int32
	var once sync.Once
	s.pool.Hook = func() {
		jobs.Add(1)
		once.Do(func() { <-gate })
	}
	const n = 40
	statuses, bodies := getAll(s, "/a.txt", n)
	waitFor(t, "the requests to wait behind the first", func() bool { return s.flights.behindOf("/a.txt") == n-1 })
	if q := s.pool.Queued(); q != 0 {
		t.Fatalf("%d jobs queued with the first one running, want none", q)
	}
	close(gate)
	for range n {
		select {
		case status := <-statuses:
			if body := <-bodies; status != 200 || body != "aaa" {
				t.Fatalf("a.txt: %d %q", status, body)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("a request behind the flight was never answered")
		}
	}
	if b := s.flights.behindOf("/a.txt"); b != -1 {
		t.Fatalf("the flight is still on its way with %d behind", b)
	}
	if n := s.waiting.count.Load(); n != 0 {
		t.Fatalf("%d requests still wait", n)
	}
	// The cache answers the next request without the pool.
	before := jobs.Load()
	if got := get(s, "GET", "/a.txt", nil).Response; string(got.Body) != "aaa" || jobs.Load() != before {
		t.Fatalf("a.txt after the flight: %d %q, %d more jobs", got.StatusCode, got.Body, jobs.Load()-before)
	}
}

// A flight holds at most maxBehind requests; those past it go to the pool
// on their own.
func TestFlightBounded(t *testing.T) {
	defer func(m int) { maxBehind = m }(maxBehind)
	maxBehind = 2
	root := tree(t, map[string]string{"a.txt": "aaa"})
	s := mustLoad(t, root, `, "check_interval": "1h", "disk_io": "pool"`)
	s.pool = filepool.New(1, 8, 5*time.Second)
	gate := make(chan struct{})
	var once sync.Once
	s.pool.Hook = func() { once.Do(func() { <-gate }) }
	const n = 6
	statuses, _ := getAll(s, "/a.txt", n)
	waitFor(t, "two behind the flight and the rest queued alone", func() bool {
		return s.flights.behindOf("/a.txt") == 2 && s.pool.Queued() == n-3
	})
	close(gate)
	for range n {
		select {
		case status := <-statuses:
			if status != 200 {
				t.Fatalf("a.txt: %d", status)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("a request was never answered")
		}
	}
}

// A flight the pool's timeout drops takes the requests behind it with it,
// each answered 503, and leaves nothing behind.
func TestFlightDropped(t *testing.T) {
	root := tree(t, map[string]string{"a.txt": "aaa", "b.txt": "bbb"})
	s := mustLoad(t, root, `, "check_interval": "1h", "disk_io": "pool"`)
	s.pool = filepool.New(1, 4, 200*time.Millisecond)
	stuck := make(chan struct{})
	defer close(stuck)
	s.pool.Hook = func() { <-stuck }
	// b.txt holds the one worker; a.txt's flight waits in the queue.
	go get(s, "GET", "/b.txt", nil)
	waitFor(t, "b.txt to hold the worker", func() bool { return s.flights.behindOf("/b.txt") == 0 && s.pool.Queued() == 0 })
	const n = 5
	statuses, _ := getAll(s, "/a.txt", n)
	waitFor(t, "a.txt's flight", func() bool { return s.flights.behindOf("/a.txt") == n-1 })
	for range n {
		select {
		case status := <-statuses:
			if status != 503 {
				t.Fatalf("a.txt behind a stuck disk: %d", status)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("a.txt behind a stuck disk was never answered")
		}
	}
	waitFor(t, "a.txt's flight to be dropped", func() bool { return s.flights.behindOf("/a.txt") == -1 })
}

// The requests behind a flight that lands take no more than half the
// pool's queue; the rest run on the goroutine that did the flight's work,
// so that the next path's first request finds room in it, where those
// behind a.txt filled it before and b.txt's flight was refused, 503.
func TestFlightLeavesRoom(t *testing.T) {
	root := tree(t, map[string]string{"a.txt": "aaa", "b.txt": "bbb"})
	s := mustLoad(t, root, `, "check_interval": "1h", "disk_io": "pool"`)
	s.pool = filepool.New(1, 4, 5*time.Second)
	s.waiting.refused = &refusals{}
	lead, behind := make(chan struct{}), make(chan struct{})
	var jobs atomic.Int32
	s.pool.Hook = func() {
		switch jobs.Add(1) {
		case 1:
			<-lead
		case 2:
			// The first behind a.txt's flight holds the worker, as a slow
			// disk would, with the rest of them queued.
			<-behind
		}
	}
	const n = 12
	statuses, _ := getAll(s, "/a.txt", n)
	waitFor(t, "a.txt's flight", func() bool { return s.flights.behindOf("/a.txt") == n-1 })
	close(lead)
	waitFor(t, "the first behind a.txt's flight to hold the worker", func() bool { return jobs.Load() == 2 })
	if q := s.pool.Queued(); q+1 > s.pool.Cap()/2 {
		t.Fatalf("those behind a.txt's flight took %d of the queue's %d", q+1, s.pool.Cap())
	}
	bstatus, _ := getAll(s, "/b.txt", 1)
	waitFor(t, "b.txt's flight to be queued", func() bool { return s.flights.behindOf("/b.txt") == 0 })
	close(behind)
	if status := <-bstatus; status != 200 {
		t.Fatalf("b.txt after a.txt's flight: %d", status)
	}
	for range n {
		if status := <-statuses; status != 200 {
			t.Fatalf("a.txt: %d", status)
		}
	}
	if full := s.waiting.refused.n[refusedQueueFull].Load(); full != 0 {
		t.Fatalf("%d refused for a full queue", full)
	}
}
