package medialib

import (
	"sync"
	"sync/atomic"
	"time"
)

// Pool runs a library's file work on goroutines of its own, so that a slow
// disk holds up those and never a fib worker: probing files, reading sample
// tables and subtitles, and reading the bytes of the files served. It is
// bounded twice: by its workers, which are all the disk is asked to do at
// once, and by its queue, past which a job is refused rather than kept.
//
// The reads go through the pool, behind the library's methods, so that a
// library kept elsewhere than on a local disk would change the pool's jobs
// and not their callers.
type Pool struct {
	mu      sync.RWMutex // read-held to queue, held to close
	closed  bool
	jobs    chan job
	timeout time.Duration
	workers int
	wg      sync.WaitGroup

	busy             atomic.Int64
	refused, expired atomic.Uint64
	// reaping says a look again in the timeout is set, for jobs waiting
	// while every worker is held, as by a disk that hangs: see reap.
	reaping atomic.Bool

	hook atomic.Pointer[func()] // run before each job, as a slow disk would; for tests
}

// job is a piece of file work. run does it; expire is called instead for a
// job that waited past the pool's timeout to be taken up.
type job struct {
	run    func()
	expire func()
	queued time.Time
}

// NewPool starts a pool of workers goroutines, which take jobs from a queue
// of queue, each within timeout of being queued. Close ends them.
func NewPool(workers, queue int, timeout time.Duration) *Pool {
	p := &Pool{jobs: make(chan job, max(queue, 1)), timeout: timeout, workers: max(workers, 1)}
	p.wg.Add(p.workers)
	for range p.workers {
		go p.work()
	}
	return p
}

func (p *Pool) work() {
	defer p.wg.Done()
	for j := range p.jobs {
		if time.Since(j.queued) > p.timeout {
			p.expired.Add(1)
			if j.expire != nil {
				j.expire()
			}
			continue
		}
		p.busy.Add(1)
		if h := p.hook.Load(); h != nil {
			(*h)()
		}
		j.run()
		p.busy.Add(-1)
	}
}

// Submit queues run, and reports false, queuing nothing, when the queue is
// full or the pool is closed. It never waits. expire, if not nil, runs in
// place of run for a job that waited past the pool's timeout: when a worker
// takes it up, or, while every worker is held, about the timeout after it
// was queued (reap); it must not block. A job queued runs, or expires, even
// when the pool is closed after it is queued.
func (p *Pool) Submit(run, expire func()) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed {
		p.refused.Add(1)
		return false
	}
	select {
	case p.jobs <- job{run: run, expire: expire, queued: time.Now()}:
	default:
		p.refused.Add(1)
		return false
	}
	if p.busy.Load() >= int64(p.workers) {
		p.watch()
	}
	return true
}

// watch sets a look at the queue in the pool's timeout, unless one is set.
func (p *Pool) watch() {
	if p.timeout > 0 && !p.reaping.Load() && p.reaping.CompareAndSwap(false, true) {
		time.AfterFunc(p.timeout, p.reap)
	}
}

// reap expires the jobs that waited past the timeout while every worker is
// held, which would otherwise wait for a worker to take them before they
// are expired: with a disk that hangs, for as long as it does. It goes once
// through the queue, expiring those past the timeout and putting the others
// back, behind any queued meanwhile; one that finds the queue full, or the
// pool closed, is expired. It looks again when the oldest left would expire,
// or in the timeout while jobs wait and every worker is held. It is
// internal/filepool's reap, for a pool of fixed workers.
func (p *Pool) reap() {
	next := time.Duration(-1)
	var gone []func()
	p.mu.RLock()
	if !p.closed && p.busy.Load() >= int64(p.workers) {
		for n := len(p.jobs); n > 0; n-- {
			var j job
			select {
			case j = <-p.jobs:
			default:
				n = 1
				continue
			}
			waited := time.Since(j.queued)
			if waited <= p.timeout {
				select {
				case p.jobs <- j:
					if left := p.timeout - waited; next < 0 || left < next {
						next = left
					}
					continue
				default:
				}
			}
			p.expired.Add(1)
			if j.expire != nil {
				gone = append(gone, j.expire)
			}
		}
	}
	p.mu.RUnlock()
	// Called with the lock let go, as an expire may Submit.
	for _, expire := range gone {
		expire()
	}
	if next >= 0 {
		time.AfterFunc(next+time.Millisecond, p.reap)
		return
	}
	p.reaping.Store(false)
	if len(p.jobs) > 0 && p.busy.Load() >= int64(p.workers) {
		p.watch()
	}
}

// Close refuses jobs from now on; the goroutines end once those queued have
// run. It does not wait for them: Wait does.
func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.closed = true
		close(p.jobs)
	}
}

// Wait waits until a closed pool's goroutines have ended.
func (p *Pool) Wait() { p.wg.Wait() }

// PoolStats is what a pool is doing.
type PoolStats struct {
	// Workers and Queue are its bounds.
	Workers int `json:"workers"`
	Queue   int `json:"queue"`
	// Queued is the jobs waiting, and Busy those running.
	Queued int `json:"queued"`
	Busy   int `json:"busy"`
	// Refused counts the jobs refused, its queue full or the pool closed,
	// and Expired those that waited past its timeout.
	Refused uint64 `json:"refused"`
	Expired uint64 `json:"expired"`
}

// Stats returns what p is doing.
func (p *Pool) Stats() PoolStats {
	return PoolStats{Workers: p.workers, Queue: cap(p.jobs), Queued: len(p.jobs), Busy: int(p.busy.Load()),
		Refused: p.refused.Load(), Expired: p.expired.Load()}
}
