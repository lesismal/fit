package static

import (
	"sync"
	"sync/atomic"

	"github.com/lesismal/fib"

	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/observe"
)

func init() {
	module.RegisterAdmin(module.AdminExtension{Capability: "static", Metrics: WriteMetrics})
}

// Why the file pool's way answered a request 503: the static handler's
// only 503s, which fit_static_refused_total counts by reason, so that the
// 5xx of fit_http_requests_total on a static route say which they were.
const (
	// refusedQueueFull: the pool's queue had no room for it, or the pool
	// refused work for a disk that hangs.
	refusedQueueFull = iota
	// refusedTimeout: the pool's timeout passed before its work claimed
	// the request, waiting to be taken up or on a disk that hangs.
	refusedTimeout
	// refusedClientGone: its client went while it waited, answered as the
	// timeout would.
	refusedClientGone
	refusedReasons
)

var refusedNames = [refusedReasons]string{"queue_full", "timeout", "client_gone"}

// refusals counts the 503s of the static handlers of one engine, by reason.
// They live while a static handler of the engine does, so they start
// again from 0 when a reload replaces the last.
type refusals struct {
	n    [refusedReasons]atomic.Uint64
	refs int // under refusalsMu
}

var (
	refusalsMu sync.Mutex
	refusalsBy = map[*fib.Engine]*refusals{}
)

// acquireRefusals returns engine's counts, for a static handler that
// serves on it to add to until it releases them.
func acquireRefusals(engine *fib.Engine) *refusals {
	refusalsMu.Lock()
	defer refusalsMu.Unlock()
	r := refusalsBy[engine]
	if r == nil {
		r = &refusals{}
		refusalsBy[engine] = r
	}
	r.refs++
	return r
}

// releaseRefusals gives up a handler's hold on engine's counts.
func releaseRefusals(engine *fib.Engine) {
	refusalsMu.Lock()
	defer refusalsMu.Unlock()
	if r := refusalsBy[engine]; r != nil {
		if r.refs--; r.refs <= 0 {
			delete(refusalsBy, engine)
		}
	}
}

// add counts a 503 for why; a nil r, a handler not provisioned, counts
// nothing.
func (r *refusals) add(why int) {
	if r != nil {
		r.n[why].Add(1)
	}
}

// Refused returns how many requests engine's static handlers answered 503,
// by reason: queue_full, timeout and client_gone; nil when none runs.
func Refused(engine *fib.Engine) map[string]uint64 {
	refusalsMu.Lock()
	r := refusalsBy[engine]
	refusalsMu.Unlock()
	if r == nil {
		return nil
	}
	out := make(map[string]uint64, refusedReasons)
	for i, name := range refusedNames {
		out[name] = r.n[i].Load()
	}
	return out
}

// WriteMetrics writes the metrics of engine's static handlers.
func WriteMetrics(w observe.MetricWriter, engine *fib.Engine) {
	got := Refused(engine)
	if got == nil {
		return
	}
	w.Family("fit_static_refused_total", "counter", "Requests the static handlers answered 503, by reason: the file pool's queue was full (queue_full), its timeout passed before its work took the request up (timeout), or the client went while the request waited (client_gone).")
	for _, name := range refusedNames {
		w.Sample("fit_static_refused_total", float64(got[name]), "reason", name)
	}
}
