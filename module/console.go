package module

import (
	"io/fs"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"

	fib "github.com/lesismal/fib"

	"github.com/lesismal/fit/app/console"
	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/logs"
)

// What a module's package adds to admin.console, the workbench's console,
// beside the Admin API's endpoints the console reaches through its admin
// module: routes the console serves itself, and the assistant. Package
// admin imports none of the packages that add them (docs/decisions/038).

// AdminListener is a listener of the config a fit runs, as an Admin API's
// host tells it (AdminListeners).
type AdminListener struct {
	Name string
	// Address is its address as the config writes it, and Bound the one
	// it is bound to, nil when it is not.
	Address string
	Bound   net.Addr
	// TLS is true when it serves TLS, and Redirect when it only redirects
	// to HTTPS (redirect_https).
	TLS      bool
	Redirect bool
	// Protocols are the protocols it offers, none for its defaults.
	Protocols []string
}

// AdminListeners is what an AdminHost tells of the listeners of the fit it
// serves. Package admin's hosts implement it; an endpoint asks for it with
// a type assertion, and finds no listeners on a host without it.
type AdminListeners interface {
	// Listeners returns the running config's listeners. It does not wait
	// for a config being applied.
	Listeners() []AdminListener
	// GraphVersion returns the version of the running config's compiled
	// graph, which changes with every config applied, 0 when none runs. It
	// does not wait.
	GraphVersion() uint64
}

// ConsoleAddition is what a module's package adds to the console of an
// Admin API.
type ConsoleAddition struct {
	// Routes adds routes to the console's admin module, served on the
	// console's fib worker in place of the in-process call of the Admin
	// API every other path under /api/ takes: paths as /api/media/library/.
	Routes func(api *console.API)
	// StreamBody, when not nil, reports whether the body of a request of
	// method to path, under the admin module (/media/library/... for
	// /api/m/admin/media/library/...), streams to its handler as it
	// arrives (app/console's Options.StreamBody).
	StreamBody func(method, path string) bool
	// Sources, when not nil, returns origins the console's pages may load
	// from beyond its own (app/console's Options.Sources). It runs on a fib
	// worker and must not wait.
	Sources func(r *http.Request) []string
}

// ConsoleExtension is a package's addition to the console.
type ConsoleExtension struct {
	// Name says whose it is, as "media".
	Name string
	// New returns what is added to the console whose Admin API host is:
	// its Closing is nil, and its Audit writes to the assistant's log.
	New func(host AdminHost) ConsoleAddition
}

var (
	consoleMu   sync.Mutex
	consoleExts []ConsoleExtension
)

// RegisterConsole adds a package's routes to the console. It is called from
// the package's init; a name registered twice, or one without New, panics.
func RegisterConsole(ext ConsoleExtension) {
	consoleMu.Lock()
	defer consoleMu.Unlock()
	if ext.Name == "" || ext.New == nil || slices.ContainsFunc(consoleExts, func(e ConsoleExtension) bool { return e.Name == ext.Name }) {
		panic("module: RegisterConsole: no name or New, or " + ext.Name + " registered twice")
	}
	consoleExts = append(consoleExts, ext)
}

// ConsoleExtensions returns what the packages registered, by name.
func ConsoleExtensions() []ConsoleExtension {
	consoleMu.Lock()
	defer consoleMu.Unlock()
	out := slices.Clone(consoleExts)
	slices.SortFunc(out, func(a, b ConsoleExtension) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Assistant is the workbench's assistant, as the console serves it: package
// assistant/attach registers the one fit ships with (RegisterAssistant), so
// that a fit built without it links none of the assistant's code.
type Assistant interface {
	// Module is the assistant's module of the workbench, ai.
	Module() *console.Module
	// Endpoints are the console's endpoints the assistant serves outside
	// its module, as its MCP server's /mcp (app/console's
	// Options.Endpoints); none when nil.
	Endpoints() map[string]console.Handler
	// Level returns user's level as admin.assistant gives it, before any
	// bound.
	Level(user string) string
	// Enabled reports whether the assistant answers; off, its module is
	// still served for its settings.
	Enabled() bool
	// Audit writes a change a request made to the assistant's audit log,
	// as AdminHost's Audit does.
	Audit(user, op string, args any, err error)
	// Close ends what the assistant runs.
	Close()
}

// AssistantStore keeps the assistant's settings, keys and the rest:
// admin.store.
type AssistantStore interface {
	Section(name string) []byte
	SetSection(name string, data []byte) error
}

// AssistantOptions are what the console gives its assistant.
type AssistantOptions struct {
	// Engine is the running engine; Settings admin.assistant, which is set,
	// and Console admin.console.
	Engine   *fib.Engine
	Settings *config.Assistant
	Console  *config.Console
	// Config returns the running config.
	Config func() *config.Config
	// Store is admin.store, nil without one.
	Store AssistantStore
	// Logf says what users changed.
	Logf func(format string, args ...any)
	// Logs returns the latest lines of fit's own log; nil when it keeps
	// none.
	Logs func(logs.Filter) []logs.Record
	// API is the Admin API's endpoints, called in process.
	API http.Handler
	// Schema is the config's JSON Schema, and SchemaZh its descriptions'
	// Chinese by their English.
	Schema   []byte
	SchemaZh func() map[string]string
	// Validate checks a config's JSON as fit validate does.
	Validate func(data []byte) error
	// LevelCap, when not nil, bounds a user's level; Cluster, when not
	// nil, is the manager of other fits the cluster tools run on, an
	// assistant.Cluster.
	LevelCap func(user string) string
	Cluster  any
	// HasUser reports whether a console user may still log in, and URL
	// returns the console's URL: the MCP server's.
	HasUser func(user string) bool
	URL     func() string
}

var (
	assistantMu  sync.Mutex
	newAssistant func(AssistantOptions) Assistant
)

// RegisterAssistant sets what makes the console's assistant. It is called
// from the package's init; a second call panics.
func RegisterAssistant(fn func(AssistantOptions) Assistant) {
	assistantMu.Lock()
	defer assistantMu.Unlock()
	if fn == nil || newAssistant != nil {
		panic("module: RegisterAssistant: nil, or registered twice")
	}
	newAssistant = fn
}

// NewAssistant returns the console's assistant o describes, nil when the
// fit was built without one.
func NewAssistant(o AssistantOptions) Assistant {
	assistantMu.Lock()
	fn := newAssistant
	assistantMu.Unlock()
	if fn == nil {
		return nil
	}
	return fn(o)
}

// ConsolePages are the workbench's pages, which admin.console serves:
// package app/workbench registers fit's (RegisterConsolePages), so that a fit
// built without them links none of their files, and refuses admin.console.
type ConsolePages struct {
	// Files are index.html and what it loads.
	Files fs.FS
	// SchemaZh returns the Chinese of the config schema's descriptions, by
	// their English, as the pages show them; the assistant answers in
	// Chinese with it.
	SchemaZh func() map[string]string
}

var (
	pagesMu sync.Mutex
	pages   *ConsolePages
)

// RegisterConsolePages sets the workbench's pages. It is called from the
// package's init; a second call, or one without Files, panics.
func RegisterConsolePages(p ConsolePages) {
	pagesMu.Lock()
	defer pagesMu.Unlock()
	if p.Files == nil || pages != nil {
		panic("module: RegisterConsolePages: no Files, or registered twice")
	}
	pages = &p
}

// ConsolePagesOf returns the workbench's pages, and false when the fit was
// built without them.
func ConsolePagesOf() (ConsolePages, bool) {
	pagesMu.Lock()
	defer pagesMu.Unlock()
	if pages == nil {
		return ConsolePages{}, false
	}
	return *pages, true
}
