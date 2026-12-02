package module

import (
	"sync"

	"github.com/lesismal/fit/config"
)

// A module's package can add to what the Admin API's GET /config/check
// finds between the running service and its config, by registering a check
// in its init: the API runs the checks the packages linked into the binary
// registered, and imports none of them.

// The kinds of a DriftDifference.
const (
	// DriftKind is a difference the running service should not have: a
	// part of the config that is not in force.
	DriftKind = "drift"
	// InfoKind is a difference worth knowing that needs no fix.
	InfoKind = "info"
)

// DriftDifference is one place a module's state and the config differ, as
// GET /config/check lists it.
type DriftDifference struct {
	// ID is stable across checks, as "cache:zone:pages:missing".
	ID string
	// Category groups the differences in the check's answer, as "cache",
	// one of the categories the API orders its answer by.
	Category string
	// Kind is DriftKind or InfoKind.
	Kind string
	// Name is the difference's subject, as the config or the runtime
	// writes it.
	Name   string
	Detail string
	// Config and Running are the two sides, when they have a value; they
	// are written as JSON.
	Config, Running any
	// Reapply, when set, is the label of the difference's fix: applying the
	// running config again. A difference without it has no fix.
	Reapply string
}

// DriftCheck returns the differences between a module's state and cfg, the
// config fit runs now. It is called while the API serves a check or a
// reconcile, under the lock of the API's configs: it must not call the
// Admin API.
type DriftCheck func(cfg *config.Config) []DriftDifference

var (
	driftMu     sync.Mutex
	driftChecks []DriftCheck
)

// RegisterDriftCheck adds a check to GET /config/check. It is called from
// the package's init.
func RegisterDriftCheck(check DriftCheck) {
	driftMu.Lock()
	defer driftMu.Unlock()
	driftChecks = append(driftChecks, check)
}

// DriftChecks returns the checks the packages registered.
func DriftChecks() []DriftCheck {
	driftMu.Lock()
	defer driftMu.Unlock()
	return append([]DriftCheck(nil), driftChecks...)
}
