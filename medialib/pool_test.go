package medialib

import (
	"sync"
	"testing"
	"time"
)

// TestPoolExpiresWhileStuck checks that a job waiting while every worker is
// held in a job that does not end, as on a disk that hangs, is expired about
// the timeout after it was queued, rather than once a worker is free; that a
// job not yet past it runs once one is; that a pool not stuck expires none;
// and that a pool closed while jobs wait expires them without a panic.
func TestPoolExpiresWhileStuck(t *testing.T) {
	const timeout = 100 * time.Millisecond
	p := NewPool(2, 8, timeout)
	release := make(chan struct{})
	var held sync.WaitGroup
	for range 2 {
		held.Add(1)
		p.Submit(func() { held.Done(); <-release }, nil)
	}
	held.Wait()

	expired := make(chan time.Duration, 1)
	queued := time.Now()
	p.Submit(func() { t.Error("an expired job ran") }, func() { expired <- time.Since(queued) })
	select {
	case d := <-expired:
		if d < timeout || d > timeout+time.Second {
			t.Fatalf("expired after %v, want about %v", d, timeout)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("not expired while every worker is held")
	}
	if st := p.Stats(); st.Expired != 1 {
		t.Fatalf("stats: %+v", st)
	}

	ran := make(chan struct{})
	p.Submit(func() { close(ran) }, func() { t.Error("expired, though a worker freed in time") })
	time.Sleep(timeout / 4)
	close(release)
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("the job did not run once workers were free")
	}

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		if !p.Submit(func() { time.Sleep(time.Millisecond); wg.Done() }, func() { t.Error("expired in a pool not stuck"); wg.Done() }) {
			wg.Done()
		}
	}
	wg.Wait()

	// Closed while stuck: the waiting job still ends, run or expired.
	hold := make(chan struct{})
	for range 2 {
		p.Submit(func() { <-hold }, nil)
	}
	done := make(chan struct{})
	p.Submit(func() { close(done) }, func() { close(done) })
	p.Close()
	time.Sleep(2 * timeout)
	close(hold)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the job queued before Close never ended")
	}
	p.Wait()
}

// TestPoolReapsInTurn checks that a job queued after another, while every
// worker is held, is not expired with it but put back, and expired in turn
// once it has waited the timeout.
func TestPoolReapsInTurn(t *testing.T) {
	const timeout = 200 * time.Millisecond
	p := NewPool(1, 8, timeout)
	hold := make(chan struct{})
	held := make(chan struct{})
	p.Submit(func() { close(held); <-hold }, nil)
	<-held
	defer func() { close(hold); p.Close(); p.Wait() }()

	first, second := make(chan time.Duration, 1), make(chan time.Duration, 1)
	queued := time.Now()
	p.Submit(func() { t.Error("the first job ran") }, func() { first <- time.Since(queued) })
	time.Sleep(timeout * 3 / 4)
	queued2 := time.Now()
	p.Submit(func() { t.Error("the second job ran") }, func() { second <- time.Since(queued2) })
	for i, ch := range []chan time.Duration{first, second} {
		select {
		case d := <-ch:
			if d < timeout || d > timeout+time.Second {
				t.Fatalf("job %d expired after %v, want about %v", i+1, d, timeout)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("job %d not expired", i+1)
		}
	}
	if st := p.Stats(); st.Expired != 2 {
		t.Fatalf("stats: %+v", st)
	}
}
