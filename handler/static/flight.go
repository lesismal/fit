package static

import "sync"

// flights holds, for each path whose requests the file pool is about to look
// at the disk for, the requests for it that came while it was on its way.
// They wait behind the first, its flight, instead of each taking a place in
// the pool's queue, and go to the pool once the flight lands, when what it
// found is in the cache. A cache that is empty, as a server just started
// has, or that has let a path go, sees as many requests for a path miss at
// once as clients ask for it: 8,192 at HttpArena's static-h2, 256
// connections with 32 streams each, twice the pool's queue, which answered
// those past it 503 at once.
type flights struct {
	mu sync.Mutex
	m  map[string]*flight
}

// flight is a path's requests waiting behind the first.
type flight struct {
	behind []poolJob
}

// poolJob is a request's work on the pool, as Submit takes it, and refuse,
// which answers it when the pool's queue has no room for it.
type poolJob struct {
	run, expire, refuse func()
}

// maxBehind bounds the requests a flight holds; those past it go to the pool
// on their own, as if no flight were on its way.
var maxBehind = fileQueue

// The ways a request that missed the cache goes to the pool.
const (
	// flightLead: the first for its path, it goes to the pool, and the
	// requests behind it once it lands.
	flightLead = iota
	// flightBehind: it waits behind the path's flight.
	flightBehind
	// flightAlone: the flight is full, and it goes to the pool on its own.
	flightAlone
)

// join adds a request for name, whose work on the pool is j, to the flight
// on its way for name, or starts one when none is.
func (f *flights) join(name string, j poolJob) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	fl := f.m[name]
	switch {
	case fl == nil:
		if f.m == nil {
			f.m = map[string]*flight{}
		}
		f.m[name] = &flight{}
		return flightLead
	case len(fl.behind) >= maxBehind:
		return flightAlone
	}
	fl.behind = append(fl.behind, j)
	return flightBehind
}

// land ends name's flight, and returns the requests that waited behind it.
func (f *flights) land(name string) []poolJob {
	f.mu.Lock()
	defer f.mu.Unlock()
	fl := f.m[name]
	delete(f.m, name)
	if fl == nil {
		return nil
	}
	return fl.behind
}

// lead sends a flight's first request to the pool. Once its work is done,
// the requests that waited behind it go to the pool each, while it has half
// its queue free, and the rest run there and then, on the pool's goroutine
// that did the flight's work: what they look for is in the cache by then,
// unless it is a file too large to keep, which each sends from disk. The
// half they leave is for the first requests of other paths' flights: a
// cold cache under 1,024 connections of 32 streams, on a disk that took
// 10ms a read, filled the queue with the requests behind the flights that
// had landed, and the next flight's first request, refused, took those
// behind it with it, 503 each. When the pool refuses the first request, or
// its timeout answers it, those behind it are answered as it was, 503.
func (s *Static) lead(name string, lead poolJob) {
	// The pool the flight goes to takes those behind it too.
	pool := s.pool
	landed := func() {
		lead.run()
		room := pool.Cap() / 2
		for _, j := range s.flights.land(name) {
			if pool.Queued() >= room || !pool.Submit(j.run, j.expire) {
				j.run()
			}
		}
	}
	dropped := func() {
		lead.expire()
		for _, j := range s.flights.land(name) {
			j.expire()
		}
	}
	if !pool.Submit(landed, dropped) {
		lead.refuse()
		for _, j := range s.flights.land(name) {
			j.refuse()
		}
	}
}
