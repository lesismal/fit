package static

import (
	"strings"
	"testing"

	"github.com/lesismal/fib"

	"github.com/lesismal/fit/observe"
)

// An engine's static handlers share its counts, written as
// fit_static_refused_total by reason, until the last of them goes.
func TestRefusedMetrics(t *testing.T) {
	e := new(fib.Engine)
	if got := Refused(e); got != nil {
		t.Fatalf("counts with no handler: %v", got)
	}
	a, b := acquireRefusals(e), acquireRefusals(e)
	if a != b {
		t.Fatal("two handlers of an engine count apart")
	}
	a.add(refusedQueueFull)
	a.add(refusedQueueFull)
	b.add(refusedTimeout)
	w := &observe.TextWriter{}
	WriteMetrics(w, e)
	for _, want := range []string{
		`fit_static_refused_total{reason="queue_full"} 2`,
		`fit_static_refused_total{reason="timeout"} 1`,
		`fit_static_refused_total{reason="client_gone"} 0`,
	} {
		if !strings.Contains(string(w.B), want) {
			t.Errorf("no %s in\n%s", want, w.B)
		}
	}
	releaseRefusals(e)
	if got := Refused(e); got["queue_full"] != 2 {
		t.Fatalf("counts with a handler left: %v", got)
	}
	releaseRefusals(e)
	w = &observe.TextWriter{}
	if WriteMetrics(w, e); Refused(e) != nil || len(w.B) != 0 {
		t.Fatalf("counts once the handlers went: %q", w.B)
	}
}
