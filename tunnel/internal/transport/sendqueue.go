//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd || windows

package transport

import (
	"errors"
	"io"
	"sync"
)

// ErrBacklog is what a SendQueue reports to Send when what it holds would
// pass its limit: the connection closes, as SetQueueLimit says, so that a
// peer that reads slower than frames are sent costs no more memory.
var ErrBacklog = errors.New("transport: send queue past its limit")

// ErrQueueClosed is what a SendQueue reports once it is closed.
var ErrQueueClosed = errors.New("transport: connection closed")

// DefaultSendQueue is what a SendQueue holds for a connection whose link
// has not set a limit yet, as the transports do before the link is made.
const DefaultSendQueue = 8 << 20

// SendQueue is what a transport whose connection cannot send without
// blocking keeps between Send and the network: an ordered, bounded queue of
// sends that one writer goroutine takes, one at a time, so that Send never
// blocks a fib worker.
//
// Send past the limit fails with ErrBacklog and closes the queue: the
// connection goes, and its link closes with it, as SetQueueLimit says. The
// zero value is not usable; make one with NewSendQueue.
type SendQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	chunks [][]byte
	bytes  int64
	limit  int64
	closed bool
	// draining is set by Drain: what is queued goes out, and nothing more
	// is taken, so that Take reports io.EOF once the queue is empty.
	draining bool
	err      error
}

// NewSendQueue returns a queue that holds at most limit bytes, or
// DefaultSendQueue when limit is not positive.
func NewSendQueue(limit int64) *SendQueue {
	if limit <= 0 {
		limit = DefaultSendQueue
	}
	q := &SendQueue{limit: limit}
	q.cond = sync.NewCond(&q.mu)
	return q
}

// SetLimit sets the most the queue may hold. A queue already holding more
// is left to drain, and refuses more until it is under the limit.
func (q *SendQueue) SetLimit(n int64) {
	if n <= 0 {
		n = DefaultSendQueue
	}
	q.mu.Lock()
	q.limit = n
	q.mu.Unlock()
}

// Put queues b after what is queued already. It does not block; past the
// limit, or once the queue is closed or draining, it fails, and past the
// limit it closes the queue. The queue takes b over.
func (q *SendQueue) Put(b []byte) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	switch {
	case q.closed:
		return q.err
	case q.draining:
		return ErrQueueClosed
	case q.bytes+int64(len(b)) > q.limit:
		q.failLocked(ErrBacklog)
		return ErrBacklog
	}
	q.chunks = append(q.chunks, b)
	q.bytes += int64(len(b))
	q.cond.Signal()
	return nil
}

// Take waits for the next send and returns it, for the writer goroutine. It
// reports io.EOF once a drained queue has gone empty, and why the queue was
// closed when it was closed before that.
func (q *SendQueue) Take() ([]byte, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for {
		if len(q.chunks) > 0 {
			b := q.chunks[0]
			q.chunks[0] = nil
			q.chunks = q.chunks[1:]
			q.bytes -= int64(len(b))
			return b, nil
		}
		switch {
		case q.closed:
			return nil, q.err
		case q.draining:
			return nil, io.EOF
		}
		q.cond.Wait()
	}
}

// Drain lets what is queued go out and takes nothing more; Take reports
// io.EOF once the queue is empty.
func (q *SendQueue) Drain() {
	q.mu.Lock()
	if !q.closed {
		q.draining = true
		q.cond.Broadcast()
	}
	q.mu.Unlock()
}

// Close drops what is queued, and Take reports err, or ErrQueueClosed when
// err is nil.
func (q *SendQueue) Close(err error) {
	if err == nil {
		err = ErrQueueClosed
	}
	q.mu.Lock()
	q.failLocked(err)
	q.mu.Unlock()
}

// Closed reports whether the queue is closed.
func (q *SendQueue) Closed() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.closed
}

// failLocked closes the queue with err and drops what it held. The caller
// holds the lock.
func (q *SendQueue) failLocked(err error) {
	if q.closed {
		return
	}
	q.closed = true
	q.err = err
	q.chunks = nil
	q.bytes = 0
	q.cond.Broadcast()
}
