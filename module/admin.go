package module

import (
	"net/http"
	"slices"
	"strings"
	"sync"

	fib "github.com/lesismal/fib"
	fibhttp "github.com/lesismal/fib/http"

	"github.com/lesismal/fit/config"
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
	// those of another fit in the same process, as in tests. An endpoint
	// sets Handler or Serve.
	Handler func(engine *fib.Engine) http.Handler
	// Serve, set in Handler's place, returns what serves it on the Admin
	// API host is: one that needs more of the API than the engine, as its
	// body limit or its shutdown.
	Serve func(host AdminHost) http.Handler
	// Console, when set, serves the endpoint on the workbench console's
	// connection too, as the admin module's /api<path> of Pattern, in
	// place of the console's proxy to the API, which answers whole
	// responses: for a stream, as server-sent events. It is called on the
	// fib worker that read the request, for the fit whose engine is engine,
	// after the console checked the session, and must not block it.
	Console func(engine *fib.Engine, c *fibhttp.Context)
}

// AdminHost is what an Admin API gives the endpoints a module's package
// adds: package admin implements it, so that the package need not import
// admin. The methods are called while a request is served, never on fit's
// data path.
type AdminHost interface {
	// Engine is the fib engine of the fit the API serves.
	Engine() *fib.Engine
	// MaxBody is the most a request's body may be, max_config_bytes.
	MaxBody() int64
	// Config is the config the fit runs now.
	Config() *config.Config
	// Closing is closed when the API shuts down, ending what streams; it is
	// nil, never closed, for the console's API, whose server ends them.
	Closing() <-chan struct{}
	// Audit writes a change a request made to the assistant's audit log,
	// as user's (the console's user, or admin-api): op and args are what
	// was asked, err how it ended. It does nothing where no log is kept.
	Audit(user, op string, args any, err error)
}

// Handle returns what serves ep on host.
func (ep AdminEndpoint) Handle(host AdminHost) http.Handler {
	if ep.Serve != nil {
		return ep.Serve(host)
	}
	return ep.Handler(host.Engine())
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
// is called from the package's init; a capability registered twice, or an
// endpoint with neither or both of Handler and Serve, panics.
func RegisterAdmin(ext AdminExtension) {
	adminMu.Lock()
	defer adminMu.Unlock()
	for _, ep := range ext.Endpoints {
		if (ep.Handler == nil) == (ep.Serve == nil) {
			panic("module: RegisterAdmin: " + ext.Capability + " " + ep.Pattern + " sets neither or both of Handler and Serve")
		}
	}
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
