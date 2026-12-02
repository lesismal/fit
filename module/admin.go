package module

import (
	"net/http"
	"slices"
	"strings"
	"sync"

	fib "github.com/lesismal/fib"

	"github.com/lesismal/fit/observe"
)

// A module's package can add to the Admin API, and to the metrics it
// serves, by registering in its init what it adds: the Admin API serves
// what the packages linked into the binary registered, and imports none of
// them, so that a build with fewer modules carries none of the others'
// code.

// AdminEndpoint is an Admin API endpoint a module's package adds.
type AdminEndpoint struct {
	// Pattern is where it is served, as http.ServeMux takes one: a method
	// and a path, as "GET /webdav/locks". It is behind the API's token as
	// every endpoint is.
	Pattern string
	// Handler returns what serves it, for the fit whose fib engine is
	// engine: what the module's handlers of that engine do, apart from
	// those of another fit in the same process, as in tests.
	Handler func(engine *fib.Engine) http.Handler
}

// AdminExtension is what a module's package adds to the Admin API.
type AdminExtension struct {
	// Capability is the name GET /node lists the endpoints under, as
	// "webdav".
	Capability string
	Endpoints  []AdminEndpoint
	// Metrics, when set, writes the package's metrics for the fit whose
	// engine is engine, among the others GET /metrics serves; it writes
	// nothing when the fit runs none of its modules.
	Metrics func(w observe.MetricWriter, engine *fib.Engine)
}

var (
	adminMu   sync.Mutex
	adminExts []AdminExtension
)

// RegisterAdmin adds a package's endpoints and metrics to the Admin API. It
// is called from the package's init; a capability registered twice panics.
func RegisterAdmin(ext AdminExtension) {
	adminMu.Lock()
	defer adminMu.Unlock()
	if ext.Capability == "" || slices.ContainsFunc(adminExts, func(e AdminExtension) bool { return e.Capability == ext.Capability }) {
		panic("module: RegisterAdmin: no capability, or " + ext.Capability + " registered twice")
	}
	adminExts = append(adminExts, ext)
}

// AdminExtensions returns what the packages registered, by capability.
func AdminExtensions() []AdminExtension {
	adminMu.Lock()
	defer adminMu.Unlock()
	out := slices.Clone(adminExts)
	slices.SortFunc(out, func(a, b AdminExtension) int { return strings.Compare(a.Capability, b.Capability) })
	return out
}
