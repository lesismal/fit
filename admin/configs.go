// Package admin is fit's control plane for config: the path every new config
// takes to the running server, the history of the configs applied, and the
// Admin API that reads and replaces them.
//
// Nothing here runs on a fib worker. Configs are applied on the goroutine of
// whoever asks, one at a time, and the Admin API is served by net/http on
// goroutines of its own; see docs/decisions/005-admin-api.md.
package admin

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lesismal/fit/access"
	"github.com/lesismal/fit/admin/store"
	"github.com/lesismal/fit/app"
	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/listener"
	"github.com/lesismal/fit/provider"
	"github.com/lesismal/fit/runtime"
)

// Sources a config can come from.
const (
	SourceFile     = "file"
	SourceAdmin    = "admin"
	SourceRollback = "rollback"
	// SourceCertificates is the running config applied again because the
	// certificate files it loaded changed.
	SourceCertificates = "certificates"
)

// ErrChanged is what an update gets when the running config is no longer the
// one its If-Match names; the API answers it with 412.
var ErrChanged = errors.New("admin: the config has changed since the ETag given in If-Match")

// Configs applies configs to a running server, one at a time and by one
// path whatever their source: SIGHUP, the Admin API, the file provider, the
// watcher of certificate files and providers. It keeps the configs it
// applied, numbered by the versions the runtime gave their graphs.
//
// What runs is the base config, the one the file and the Admin API write,
// with what each provider provides merged into it, by package provider's
// rules: the base config wins over every provider, and a provider added
// earlier over those added later.
type Configs struct {
	rt     *runtime.Runtime
	server *listener.Server
	env    runtime.Env
	// first is the config fit started with, whose access log and Admin API
	// stay until a restart.
	first *config.Config
	// currentCfg is the config the running version loaded, which
	// GET /config/check compares the runtime with; under mu.
	currentCfg *config.Config
	keep       int

	mu      sync.Mutex // held for a whole Apply, so that applies follow one another
	history []*Version // oldest first; the last is the running config

	// providers are the names of the providers, in their order of
	// precedence, and parts what each provided last that was applied;
	// both under mu.
	providers []string
	parts     map[string]*provider.Part

	// reloads and failures count the configs Update tried to apply, from
	// loading on, and those that failed.
	reloads, failures atomic.Uint64

	// certSrcMu guards certSrc, where the running config's certificates
	// come from, which its served certificates are matched with.
	// certSrcMu 保护 certSrc：运行中配置的证书来源，用于匹配所服务的证书。
	certSrcMu sync.Mutex
	certSrc   *certSourceIndex

	// With a store, admin is the bootstrap file's, put into every config
	// as it loads, save writes a base config to the store, and saved is
	// the hash of what was written last; all under mu.
	admin []byte
	save  func([]byte) error
	saved [sha256.Size]byte

	// With a console, users are the console users whose passwords changed
	// since fit started, and saveUsers, when not nil, writes a new list
	// beside the config in the store; all under mu.
	users     []store.User
	saveUsers func([]store.User) error

	// apps runs the agent's and the tunnel's roles, or is nil; under mu.
	apps *app.Manager

	// adminAccess and consoleAccess are the client addresses the Admin API
	// and the console serve, as the running graph says (runtime.Graph's
	// AdminAccess and ConsoleAccess): set by every config applied, though
	// the rest of admin is read only when fit starts.
	adminAccess, consoleAccess access.Gate

	// sealer is the store, when there is one, whose key seals and opens
	// the fitstore files exported and imported.
	sealer *store.Store

	// tokens are the Admin API's own tokens (decision 040), kept in the
	// store's section, or in memory without a store; their own lock, since
	// the Admin API's guard reads them on every request.
	tokens apiTokens

	// tunnel is the Admin API's encrypted tunnel (decision 041), made by
	// Start, which the console's server reads through tunnelManager.
	tunnel atomic.Pointer[tunnelManager]

	// tempUser is the console user whose password is a temporary one, as
	// fit run -admin makes it, until tempUntil; while tempUser is set the
	// Admin API refuses every request. Under tempMu, a lock of its own,
	// since the Admin API's guard reads it on every request.
	tempMu    sync.Mutex
	tempUser  string
	tempUntil time.Time

	// node is who this fit is, for GET /node; console is set once
	// admin.console runs.
	node    atomic.Pointer[Node]
	console atomic.Bool

	// managed is what a manager of many fits owns here (managed.go).
	managed managedState
}

// Version is a config that was applied.
type Version struct {
	// Number is the version the runtime gave the config's graph.
	Number uint64 `json:"version"`
	// Applied is when the config was applied, and Source where it came from.
	Applied time.Time `json:"applied"`
	Source  string    `json:"source"`
	// Bytes is the size of the config as written, and ETag a strong entity
	// tag of it, which If-Match compares.
	Bytes int    `json:"bytes"`
	ETag  string `json:"etag"`

	data []byte
	// baseSource is where data came from: the source of the last change to
	// the base config, or of the version a rollback took it from.
	baseSource string
	// effective is the config that ran: data with what providers provided
	// merged into it, data itself when they provided nothing. sources and
	// shadowed say where its parts came from and what was left out.
	effective []byte
	sources   []provider.Source
	shadowed  []provider.Shadowed
}

// Data returns the base config as it was written: without what providers
// provided. The caller must not change it.
func (v *Version) Data() []byte { return v.data }

// Effective returns the config that ran: the base config with what
// providers provided merged into it. The caller must not change it.
func (v *Version) Effective() []byte { return v.effective }

// Result is what applying a config did.
type Result struct {
	Version uint64
	ETag    string
	Source  string
	// Added and Removed are the listeners bound and those taken away.
	Added, Removed []listener.Addr
	// Warnings are changes in the config that take effect only when fit
	// restarts.
	Warnings []string
	// Deprecated are the names the config uses that were renamed, each
	// with its path and its position in the config applied.
	Deprecated config.Errors
	// DryRun says that the config was only checked, as Configs.DryRun does: Version
	// and ETag are then the running config's, still running, NewETag the
	// ETag the config checked would have once applied, and Unchanged says
	// it is the running config itself. Added and Removed are the listeners
	// an apply would bind and take away.
	DryRun    bool
	NewETag   string
	Unchanged bool
}

// NewConfigs returns the Configs of server, whose runtime rt is running
// first, compiled from data, as its current graph. Compiling a config takes
// env, and keep is how many configs, the running one included, are kept to
// be read back.
func NewConfigs(rt *runtime.Runtime, server *listener.Server, env runtime.Env, first *config.Config, data []byte, source string, keep int) *Configs {
	cs := &Configs{rt: rt, server: server, env: env, first: first, currentCfg: first, keep: max(keep, 1), parts: map[string]*provider.Part{}}
	cs.node.Store(newNode())
	if first != nil {
		applyProfiling(first.Pprof)
	}
	var version uint64
	if g := rt.Current(); g != nil {
		version = g.Version
		cs.setAccess(g)
		g.Release()
	}
	m, err := provider.Merge(data, source, nil)
	if err != nil {
		m = &provider.Merged{Data: data}
	}
	cs.record(version, data, source, source, m)
	return cs
}

// UseStore keeps the base configs applied from here on with save, which
// writes one to the store, and puts admin, the bootstrap file's admin as
// JSON, into every config as it loads. The base configs are then without
// admin, and one that sets it is refused. The running config is taken to be
// saved already.
func (cs *Configs) UseStore(admin []byte, save func(data []byte) error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.admin, cs.save = admin, save
	cs.saved = sha256.Sum256(cs.history[len(cs.history)-1].data)
}

// UseConsoleUsers gives Configs the console users whose passwords changed
// since fit started, and save, which writes a new list beside the config in
// the store.
func (cs *Configs) UseConsoleUsers(users []store.User, save func([]store.User) error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.users, cs.saveUsers = slices.Clone(users), save
}

// UseSealer gives Configs the store whose key seals and opens the fitstore
// files exported and imported without a password of their own.
func (cs *Configs) UseSealer(st *store.Store) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.sealer = st
}

// Sealer returns the store UseSealer gave, or nil.
func (cs *Configs) Sealer() *store.Store {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.sealer
}

// UseTemporaryPassword says that the console user's password is a temporary
// one, good until until: the console asks for it to be changed first, and
// the Admin API refuses every request until it is.
func (cs *Configs) UseTemporaryPassword(user string, until time.Time) {
	cs.tempMu.Lock()
	defer cs.tempMu.Unlock()
	cs.tempUser, cs.tempUntil = user, until
}

// TemporaryPassword returns the console user whose password is temporary,
// and until when, or "" when none is.
func (cs *Configs) TemporaryPassword() (string, time.Time) {
	cs.tempMu.Lock()
	defer cs.tempMu.Unlock()
	return cs.tempUser, cs.tempUntil
}

func (cs *Configs) passwordChanged(user string) {
	cs.tempMu.Lock()
	defer cs.tempMu.Unlock()
	if cs.tempUser == user {
		cs.tempUser, cs.tempUntil = "", time.Time{}
	}
}

// ConsoleUsers returns the console users whose passwords changed since fit
// started, and whether a store keeps them.
func (cs *Configs) ConsoleUsers() (users []store.User, stored bool) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return slices.Clone(cs.users), cs.saveUsers != nil
}

// SetConsoleUsers writes users beside the config, then keeps them; it gives
// an error and keeps the old list when there is no store or the write fails.
// The write is the config's own, small one, and is made here under mu.
func (cs *Configs) SetConsoleUsers(users []store.User) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if cs.saveUsers == nil {
		return errors.New("admin: no store keeps the console users")
	}
	if err := cs.saveUsers(users); err != nil {
		return err
	}
	cs.users = slices.Clone(users)
	return nil
}

// SetConsolePassword writes hash as username's console password hash beside
// the config in the store, replacing the user's own or adding it; the read
// and the write are one step, so that two changes at once do not lose one.
// It gives an error, and changes nothing, when no store keeps the users or
// the write fails.
func (cs *Configs) SetConsolePassword(username, hash string) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if cs.saveUsers == nil {
		return errors.New("admin: no store keeps the console users")
	}
	out := make([]store.User, 0, len(cs.users)+1)
	found := false
	for _, u := range cs.users {
		if u.Username == username {
			u.PasswordHash = hash
			found = true
		}
		out = append(out, u)
	}
	if !found {
		out = append(out, store.User{Username: username, PasswordHash: hash})
	}
	if err := cs.saveUsers(out); err != nil {
		return err
	}
	cs.users = out
	cs.passwordChanged(username)
	return nil
}

// etagOf is the ETag of data, a base config as written: a strong entity
// tag of its hash.
func etagOf(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:12]) + `"`
}

func (cs *Configs) record(version uint64, data []byte, source, baseSource string, m *provider.Merged) {
	cs.history = append(cs.history, &Version{Number: version, Applied: time.Now(), Source: source, Bytes: len(data),
		ETag: etagOf(data), data: data, baseSource: baseSource,
		effective: m.Data, sources: m.Sources, shadowed: m.Shadowed})
	if n := len(cs.history) - cs.keep; n > 0 {
		clear(cs.history[:n])
		cs.history = slices.Delete(cs.history, 0, n)
	}
}

// Apply loads data as a config, compiles it and moves the server to it, as
// one step: on any failure the running config stays. A config that does not
// load or compile gives config.Errors; a listener that cannot be bound gives
// the error that said so. Apply keeps data, which the caller must not change
// afterwards.
func (cs *Configs) Apply(data []byte, source string) (Result, error) {
	return cs.Update(source, "", func(*Version) ([]byte, error) { return data, nil })
}

// Update applies the config edit makes from the running one, as Apply does,
// with no other config applied between the two: edits from many writers at
// once each start from the one before, and none is lost. When ifMatch is
// not empty, it is an If-Match field's value, and Update gives ErrChanged,
// calling nothing, unless it names the running config's ETag or is "*". An
// error from edit is returned as it is.
func (cs *Configs) Update(source, ifMatch string, edit func(cur *Version) ([]byte, error)) (Result, error) {
	return cs.update(source, ifMatch, false, func(cur *Version) ([]byte, string, error) {
		data, err := edit(cur)
		return data, source, err
	})
}

// DryRun is Update without applying: the config edit makes from the running
// one takes the whole path an apply takes, If-Match, merged with what
// providers provide, loaded and compiled, every module provisioned and the
// listeners' new addresses tried, and gives the errors an apply would give,
// or a Result with DryRun set and the warnings an apply would give. Nothing
// changes: not the running config, its version, the history, the store,
// nor the counts of reloads. Compiling takes no engine, as fit validate's
// does, so that the upstreams' pools dial nothing and probe nothing.
func (cs *Configs) DryRun(source, ifMatch string, edit func(cur *Version) ([]byte, error)) (Result, error) {
	return cs.update(source, ifMatch, true, func(cur *Version) ([]byte, string, error) {
		data, err := edit(cur)
		return data, source, err
	})
}

// update is Update, or DryRun when dry, with edit saying where the base
// config it gives came from.
func (cs *Configs) update(source, ifMatch string, dry bool, edit func(cur *Version) (data []byte, baseSource string, err error)) (Result, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cur := cs.history[len(cs.history)-1]
	if ifMatch != "" && !etagMatches(ifMatch, cur.ETag) {
		return Result{}, ErrChanged
	}
	data, baseSource, err := edit(cur)
	if err != nil {
		return Result{}, err
	}
	// A dry run counts nothing: it is not a reload.
	failed := func() {
		if !dry {
			cs.failures.Add(1)
		}
	}
	// Comments and trailing commas are blanked out, so that what is kept,
	// merged with providers and edited by JSON pointer is standard JSON.
	if data, err = config.Standardize(data); err != nil {
		failed()
		return Result{}, config.Errors{err.(*config.Error)}
	}
	if cs.admin != nil && hasAdmin(data) {
		failed()
		return Result{}, errAdminInStore
	}
	if dry {
		r, c, err := cs.check(data, baseSource, cs.parts, source)
		if err != nil {
			return Result{}, err
		}
		r.Version, r.ETag, r.NewETag = cur.Number, cur.ETag, etagOf(data)
		r.Unchanged = r.NewETag == cur.ETag
		r.Warnings = append(r.Warnings, cs.restartWarnings(c)...)
		return r, nil
	}
	cs.reloads.Add(1)
	r, c, m, err := cs.apply(data, baseSource, cs.parts, source)
	if err != nil {
		cs.failures.Add(1)
		return Result{}, err
	}
	cs.record(r.Version, data, source, baseSource, m)
	r.ETag = cs.history[len(cs.history)-1].ETag
	if sum := sha256.Sum256(data); cs.save != nil && sum != cs.saved {
		if err := cs.save(data); err != nil {
			r.Warnings = append(r.Warnings, fmt.Sprintf("the config runs, but was not saved to the store: %v", err))
		} else {
			cs.saved = sum
		}
	}
	r.Warnings = append(r.Warnings, cs.restartWarnings(c)...)
	return r, nil
}

// restartWarnings are the changes c makes that take effect only when fit
// restarts.
func (cs *Configs) restartWarnings(c *config.Config) []string {
	var warnings []string
	if !sameAccessLog(cs.first.AccessLog, c.AccessLog) {
		warnings = append(warnings, "access_log changed; the change takes effect when fit restarts")
	}
	if !sameLog(cs.first.Log, c.Log) {
		warnings = append(warnings, "log's output or format changed; the change takes effect when fit restarts")
	}
	if !sameAdmin(cs.first.Admin, c.Admin) {
		warnings = append(warnings, "admin changed; the change takes effect when fit restarts")
	}
	if !sameACME(cs.first.ACME, c.ACME) {
		warnings = append(warnings, "acme changed; the change takes effect when fit restarts")
	}
	if !sameJSON(cs.first.Telemetry, c.Telemetry) {
		warnings = append(warnings, "telemetry changed; the change takes effect when fit restarts")
	}
	if !sameJSON(cs.first.Engine, c.Engine) {
		warnings = append(warnings, "engine changed; the change takes effect when fit restarts")
	}
	if !sameProviders(cs.first.Providers, c.Providers) {
		warnings = append(warnings, "providers changed; the change takes effect when fit restarts")
	}
	// The listeners' engine takes these limits when it starts; the others
	// apply on a reload.
	was, now := &cs.first.Limits, &c.Limits
	for _, l := range []struct {
		field    string
		was, now any
	}{
		{"max_conns", was.Conns(), now.Conns()},
		{"max_pending_bytes", was.PendingBytes(), now.PendingBytes()},
		{"max_write_queue_bytes", was.QueueBytes(), now.QueueBytes()},
	} {
		if l.was != l.now {
			warnings = append(warnings, "limits."+l.field+" changed; the change takes effect when fit restarts")
		}
	}
	return warnings
}

// apply merges parts into data, the base config, whose source is
// baseSource, and loads, compiles and applies the result. Errors are
// reported where they were written: in the base config, or in what a
// provider provided. cs.mu must be held.
func (cs *Configs) apply(data []byte, baseSource string, parts map[string]*provider.Part, source string) (Result, *config.Config, *provider.Merged, error) {
	c, m, err := cs.load(data, baseSource, parts)
	if err != nil {
		return Result{}, nil, nil, err
	}
	env := cs.env
	env.Previous = cs.rt.Current()
	g, err := runtime.Compile(c, env)
	if env.Previous != nil {
		env.Previous.Release()
	}
	if err != nil {
		return Result{}, nil, nil, m.Errors(err)
	}
	added, removed, err := cs.server.Reload(g)
	if err != nil {
		return Result{}, nil, nil, err
	}
	// The runtime holds g now, and only Apply swaps graphs while fit runs,
	// so g is still current. The levels, the time zone and the files'
	// rotation of the logs follow the config.
	var warnings []string
	if l := cs.env.Log; l != nil {
		if err := l.SetConfig(c.Log); err != nil {
			warnings = append(warnings, err.Error())
		}
	}
	if l := cs.env.AccessLog; l != nil {
		if err := l.SetConfig(c.AccessLog); err != nil {
			warnings = append(warnings, err.Error())
		}
	}
	if cs.apps != nil {
		if err := cs.apps.Apply(c); err != nil {
			warnings = append(warnings, strings.Split(err.Error(), "\n")...)
		}
	}
	var deprecated config.Errors
	if ws := c.Warnings(); len(ws) > 0 {
		deprecated = config.AsErrors(m.Errors(ws))
	}
	// The runtime's sampling for the block and mutex profiles follows the
	// config, and so do who the Admin API and the console serve.
	applyProfiling(c.Pprof)
	cs.setAccess(g)
	// What the check compares the runtime with is this config, not the one
	// it replaced.
	cs.currentCfg = c
	return Result{Version: g.Version, Source: source, Added: added, Removed: removed, Warnings: warnings, Deprecated: deprecated}, c, m, nil
}

// setAccess has the Admin API and the console serve whom g says.
func (cs *Configs) setAccess(g *runtime.Graph) {
	cs.adminAccess.Set(g.AdminAccess)
	cs.consoleAccess.Set(g.ConsoleAccess)
}

// load merges parts into data, the base config, whose source is
// baseSource, and loads the result, with the bootstrap file's admin when
// there is a store. Errors are reported where they were written. cs.mu must
// be held.
func (cs *Configs) load(data []byte, baseSource string, parts map[string]*provider.Part) (*config.Config, *provider.Merged, error) {
	var ordered []*provider.Part
	for _, name := range cs.providers {
		if p := parts[name]; p != nil {
			ordered = append(ordered, p)
		}
	}
	m := &provider.Merged{Data: data}
	if json.Valid(data) {
		merged, err := provider.Merge(data, baseSource, ordered)
		switch {
		case err == nil:
			m = merged
		case len(ordered) > 0:
			return nil, nil, err
		}
		// With nothing to merge, a base config that cannot take parts
		// is loaded as it is, for its own errors.
	}
	loaded := m.Data
	if cs.admin != nil {
		loaded = WithAdmin(m.Data, cs.admin)
	}
	c, err := config.Load(loaded)
	if err != nil {
		return nil, nil, m.Errors(err)
	}
	return c, m, nil
}

// check is apply without applying: data is merged, loaded and compiled, as
// fit validate compiles, with no engine, and the listeners the graph would
// bind are tried by the server, which binds none of them; the graph is
// released at once. cs.mu must be held.
func (cs *Configs) check(data []byte, baseSource string, parts map[string]*provider.Part, source string) (Result, *config.Config, error) {
	c, m, err := cs.load(data, baseSource, parts)
	if err != nil {
		return Result{}, nil, err
	}
	g, err := runtime.Compile(c, runtime.Env{})
	if err != nil {
		return Result{}, nil, m.Errors(err)
	}
	defer g.Release()
	r := Result{Source: source, DryRun: true}
	if cs.server != nil {
		if r.Added, r.Removed, err = cs.server.Plan(g); err != nil {
			return Result{}, nil, err
		}
	}
	if ws := c.Warnings(); len(ws) > 0 {
		r.Deprecated = config.AsErrors(m.Errors(ws))
	}
	return r, c, nil
}

// Reloads returns how many configs were tried, from loading on, since fit
// started, and how many of them failed; the config fit started with is not
// counted.
func (cs *Configs) Reloads() (tried, failed uint64) { return cs.reloads.Load(), cs.failures.Load() }

// Reapply applies the running config again, as a new version, so that what
// it loads from files, its certificates, is loaded again.
func (cs *Configs) Reapply(source string) (Result, error) {
	return cs.Reload(source, "", false)
}

// Reload is Reapply with an If-Match field's value, as Update takes it, and,
// when dry, checked as DryRun checks a config, not applied: what POST
// /reload does.
func (cs *Configs) Reload(source, ifMatch string, dry bool) (Result, error) {
	return cs.update(source, ifMatch, dry, func(cur *Version) ([]byte, string, error) { return cur.data, cur.baseSource, nil })
}

// Rollback applies again the config applied as version n, as a new version.
// It gives a *RequestError with status 404 when n is no longer kept.
func (cs *Configs) Rollback(n uint64, ifMatch string) (Result, error) {
	return cs.update(SourceRollback, ifMatch, false, func(*Version) ([]byte, string, error) {
		// update holds the lock.
		if v := cs.find(n); v != nil {
			return v.data, v.baseSource, nil
		}
		return nil, "", notFound("version %d is not kept", n)
	})
}

// providerName is what a provider's name must look like.
var providerName = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,62}$`)

// AddProvider adds a provider, named name, whose parts Provide applies. A
// provider added earlier wins over those added later. The names of the
// base config's sources, file, admin, rollback and certificates, are
// taken.
func (cs *Configs) AddProvider(name string) error {
	if !providerName.MatchString(name) {
		return fmt.Errorf("admin: provider name %q: lower-case letters, digits, '.', '_' and '-', starting with a letter or digit, at most 63", name)
	}
	if slices.Contains([]string{SourceFile, SourceAdmin, SourceRollback, SourceCertificates}, name) {
		return fmt.Errorf("admin: provider name %q is a source of the base config", name)
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if slices.Contains(cs.providers, name) {
		return fmt.Errorf("admin: provider %q is added already", name)
	}
	cs.providers = append(cs.providers, name)
	return nil
}

// Provide applies data, all that the provider name provides now, as
// provider.Parse reads it, merged into the running base config, as a new
// version whose source is name. On any failure the running config stays,
// and so does what the provider provided before; errors in data are
// config.Errors with positions in data. Data the same as the provider's
// last is not applied again. Provide keeps data, which the caller must not
// change afterwards.
func (cs *Configs) Provide(name string, data []byte) (Result, error) {
	p, err := provider.Parse(name, data)
	if err != nil {
		return Result{}, err
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if !slices.Contains(cs.providers, name) {
		return Result{}, fmt.Errorf("admin: no provider %q was added", name)
	}
	cur := cs.history[len(cs.history)-1]
	if old := cs.parts[name]; old != nil && bytes.Equal(old.Data(), p.Data()) {
		return Result{Version: cur.Number, ETag: cur.ETag, Source: name}, nil
	}
	parts := make(map[string]*provider.Part, len(cs.parts)+1)
	for k, v := range cs.parts {
		parts[k] = v
	}
	parts[name] = p
	cs.reloads.Add(1)
	r, _, m, err := cs.apply(cur.data, cur.baseSource, parts, name)
	if err != nil {
		cs.failures.Add(1)
		return Result{}, err
	}
	cs.parts = parts
	cs.record(r.Version, cur.data, name, cur.baseSource, m)
	r.ETag = cur.ETag
	return r, nil
}

// Effective is the running config as it runs, and where its parts came
// from: GET /config/effective's answer.
type Effective struct {
	Version uint64 `json:"version"`
	// ETag is the base config's.
	ETag string `json:"etag"`
	// Precedence lists the sources, the base config's first, from the one
	// that wins to the one that loses.
	Precedence []string        `json:"precedence"`
	Config     json.RawMessage `json:"config"`
	// Sources says where each member of Config came from, element by
	// element in its arrays.
	Sources []provider.Source `json:"sources"`
	// Shadowed lists what providers provided and Config leaves out,
	// because a source before them took its name.
	Shadowed []provider.Shadowed `json:"shadowed,omitempty"`
}

// CurrentConfig returns the config the running version loaded: the base
// config as it was written, what providers provided merged into it. The
// caller must not change it.
func (cs *Configs) CurrentConfig() *config.Config {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.currentCfg
}

// Effective returns the running config as it runs.
func (cs *Configs) Effective() Effective {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	v := cs.history[len(cs.history)-1]
	return Effective{Version: v.Number, ETag: v.ETag, Precedence: append([]string{v.baseSource}, cs.providers...),
		Config: v.effective, Sources: v.sources, Shadowed: v.shadowed}
}

// etagMatches reports whether an If-Match field's value names etag: "*",
// or a list of entity tags one of which is etag, compared strongly.
func etagMatches(field, etag string) bool {
	for t := range strings.SplitSeq(field, ",") {
		if t = strings.TrimSpace(t); t == "*" || t == etag {
			return true
		}
	}
	return false
}

// Current returns the running config.
func (cs *Configs) Current() *Version {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.history[len(cs.history)-1]
}

// Versions returns the configs kept, oldest first.
func (cs *Configs) Versions() []*Version {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return slices.Clone(cs.history)
}

// Version returns the config applied as version n, if it is still kept.
func (cs *Configs) Version(n uint64) (*Version, bool) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	v := cs.find(n)
	return v, v != nil
}

// find returns version n, or nil. cs.mu must be held.
func (cs *Configs) find(n uint64) *Version {
	for _, v := range cs.history {
		if v.Number == n {
			return v
		}
	}
	return nil
}

// sameAccessLog reports whether a and b are the same access log, but for
// its level, which a reload changes.
func sameAccessLog(a, b *config.AccessLog) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Output == b.Output && a.FlushInterval == b.FlushInterval && a.BufferBytes == b.BufferBytes &&
		a.Format == b.Format
}

// sameLog reports whether every logger of a and b writes to the same output
// in the same format; their levels a reload changes.
func sameLog(a, b *config.Log) bool {
	for _, name := range config.Loggers {
		if a.OutputOf(name) != b.OutputOf(name) || a.FormatOf(name) != b.FormatOf(name) {
			return false
		}
	}
	return true
}

func sameProviders(a, b []config.Provider) bool { return sameJSON(a, b) }

func sameJSON(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Equal(ja, jb)
}

func sameACME(a, b *config.ACME) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Directory == b.Directory && a.Email == b.Email && a.CAFile == b.CAFile && a.Storage == b.Storage &&
		a.MaxConcurrent == b.MaxConcurrent && a.Timeout == b.Timeout && a.RequestTimeout == b.RequestTimeout &&
		slices.Equal(a.ChallengeTypes(), b.ChallengeTypes()) && sameOnDemand(a.OnDemand, b.OnDemand) &&
		sameJSON(a.SharedStorage, b.SharedStorage)
}

func sameOnDemand(a, b *config.OnDemand) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Ask == b.Ask && a.Limit() == b.Limit() && a.Every() == b.Every() && a.Names() == b.Names() && a.Wait() == b.Wait()
}

func sameAdmin(a, b *config.Admin) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Addr() == b.Addr() && a.TokenFile == b.TokenFile && a.HistoryLen() == b.HistoryLen() && a.NodeID == b.NodeID &&
		a.ConfigBytes() == b.ConfigBytes() && a.Conns() == b.Conns() &&
		a.CertFile == b.CertFile && a.KeyFile == b.KeyFile && a.ClientCAFile == b.ClientCAFile
}
