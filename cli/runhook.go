package cli

import (
	"io"
	"slices"
	"strings"
	"sync"

	fib "github.com/lesismal/fib"

	"github.com/lesismal/fit/admin"
	"github.com/lesismal/fit/admin/store"
	appconsole "github.com/lesismal/fit/app/console"
	"github.com/lesismal/fit/config"
)

// A package adds to what fit run starts beside the Admin API, as the
// manager of other fits (admin.cluster) and the link of a member to one
// (admin.cluster_member), by registering a RunHook from its init: a build
// without the package carries none of its code, and refuses a config that
// asks for it.

// RunEnv is what fit run gives a RunHook, once the Admin API runs and before
// the console starts.
type RunEnv struct {
	Config *config.Config
	// Engine is the listeners' engine.
	Engine *fib.Engine
	// Store is admin.store, nil without one.
	Store   *store.Store
	Configs *admin.Configs
	// Admin is the Admin API's server; nil without admin.
	Admin  *admin.Server
	NodeID string
	// BesidePrefix is where what fit keeps beside the config goes
	// (app.BesidePrefix), "" for a config on standard input.
	BesidePrefix string
	// Logf writes to the admin logger, Warnf to standard error as fit
	// run's warnings are.
	Logf, Warnf    func(format string, args ...any)
	Stdout, Stderr io.Writer
	// Applied reports a config applied, as fit run prints them.
	Applied func(admin.Result)
}

// RunParts is what a RunHook started.
type RunParts struct {
	// Modules, when not nil, returns console modules shown before the
	// roles'.
	Modules func() []*appconsole.Module
	// Console, when not nil, is what the console adds for the hook
	// (admin.ConsoleExtras); one hook at most sets it.
	Console *admin.ConsoleExtras
	// ConsoleStarted, when not nil, is called once the console runs.
	ConsoleStarted func(*admin.Console)
	// AfterConsole, when not nil, starts what comes once the console runs,
	// or without one: its error stops fit run.
	AfterConsole func() error
	// Close stops what the hook started, after the console and the Admin
	// API, before the roles and the listeners; it may be called twice.
	Close func()
}

// RunHook is what a package adds to fit run.
type RunHook struct {
	// Name is the hook's, as "cluster".
	Name string
	// Start starts what env.Config asks of the hook; nil parts when it
	// asks for nothing.
	Start func(env RunEnv) (*RunParts, error)
}

var (
	runHooksMu sync.Mutex
	runHooks   []RunHook
)

// RegisterRunHook adds h to fit run. It is called from a package's init; a
// name registered twice panics.
func RegisterRunHook(h RunHook) {
	runHooksMu.Lock()
	defer runHooksMu.Unlock()
	if h.Name == "" || h.Start == nil || slices.ContainsFunc(runHooks, func(o RunHook) bool { return o.Name == h.Name }) {
		panic("cli: RegisterRunHook: " + h.Name + " has no name or no Start, or is registered twice")
	}
	runHooks = append(runHooks, h)
}

// registeredRunHooks returns the hooks, by name.
func registeredRunHooks() []RunHook {
	runHooksMu.Lock()
	defer runHooksMu.Unlock()
	out := slices.Clone(runHooks)
	slices.SortFunc(out, func(a, b RunHook) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// hasRunHook reports whether a hook named name is registered.
func hasRunHook(name string) bool {
	return slices.ContainsFunc(registeredRunHooks(), func(h RunHook) bool { return h.Name == name })
}
