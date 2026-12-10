package assistant

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/lesismal/fit/assistant/internal/fakeapi"
	"github.com/lesismal/fit/config"
)

// The fixed locks of fakeWebDAV: a Finder window's on /dav, and one a
// client that crashed left on /dav/docs, taken by alice.
const (
	davLockFinder = "urn:uuid:11111111-1111-1111-1111-111111111111"
	davLockStale  = "urn:uuid:22222222-2222-2222-2222-222222222222"
	davLockCarol  = "urn:uuid:33333333-3333-3333-3333-333333333333"
)

// webdavBase is a config with a WebDAV share of /srv/dav.
const webdavBase = `{"listeners": [{"name": "web", "address": "127.0.0.1:0"}],
"routes": [{"name": "dav", "match": {"path": ["/dav", "/dav/*"]},
  "handler": {"module": "webdav", "params": {"root": "/srv/dav"}}}],
"admin": {"address": "127.0.0.1:2019"}}`

// fakeWebDAV is the Admin API's /webdav endpoints as package webdav
// answers them: a share's counters, the locks held, a removal.
type fakeWebDAV struct {
	mu      sync.Mutex
	reqs    []string
	held    map[string]bool
	changes []string
	down    bool           // the handler is not in the build: 404
	fail    map[string]int // "METHOD /path" answers this status
}

func newFakeWebDAV() *fakeWebDAV {
	return &fakeWebDAV{held: map[string]bool{davLockFinder: true, davLockStale: true, davLockCarol: true}, fail: map[string]int{}}
}

func (f *fakeWebDAV) lockBody(id string) string {
	path, principal := "/dav", "bob"
	switch id {
	case davLockStale:
		path, principal = "/dav/docs", "alice"
	case davLockCarol:
		path, principal = "/dav/photos", "carol"
	}
	return `{"root": "/srv/dav", "path": "` + path + `", "token": "` + id + `", "depth": "infinity", "scope": "exclusive",
"principal": "` + principal + `", "owner": "<D:href>mailto:` + principal + `@example.com</D:href>",
"expires": "2026-12-10T21:00:00Z"}`
}

func (f *fakeWebDAV) handler(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, status int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
	gate := func(w http.ResponseWriter, r *http.Request) bool {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.reqs = append(f.reqs, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get(ConsoleUserHeader)+" "+string(b)))
		if r.Method != "GET" {
			f.changes = append(f.changes, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+r.Header.Get(ConsoleUserHeader)+" "+string(b)))
		}
		if f.down {
			answer(w, 404, `{"error": "not found"}`)
			return false
		}
		if st := f.fail[r.Method+" "+r.URL.Path]; st != 0 {
			answer(w, st, `{"error": "scripted failure"}`)
			return false
		}
		return true
	}
	mux.HandleFunc("GET /webdav", func(w http.ResponseWriter, r *http.Request) {
		if gate(w, r) {
			f.mu.Lock()
			defer f.mu.Unlock()
			answer(w, 200, `[{"root": "/srv/dav", "locks_in": "memory", "handlers": 1, "locks": `+strconv.Itoa(len(f.held))+`,
"max_locks": 10000, "requests": {"PROPFIND": 7, "GET": 3}, "uploaded_bytes": 1000, "downloaded_bytes": 2000,
"puts": 2, "puts_failed": 1, "overloaded": 0, "pool_queued": 0}]`)
		}
	})
	mux.HandleFunc("GET /webdav/locks", func(w http.ResponseWriter, r *http.Request) {
		if gate(w, r) {
			f.mu.Lock()
			defer f.mu.Unlock()
			var list []string
			for _, id := range []string{davLockFinder, davLockStale, davLockCarol} {
				if !f.held[id] {
					continue
				}
				if root := r.URL.Query().Get("root"); root != "" && root != "/srv/dav" {
					continue
				}
				list = append(list, f.lockBody(id))
			}
			answer(w, 200, `[`+strings.Join(list, ", ")+`]`)
		}
	})
	mux.HandleFunc("DELETE /webdav/locks/{token}", func(w http.ResponseWriter, r *http.Request) {
		if gate(w, r) {
			f.mu.Lock()
			defer f.mu.Unlock()
			id := r.PathValue("token")
			if !f.held[id] {
				answer(w, 404, `{"error": "no such lock"}`)
				return
			}
			delete(f.held, id)
			w.WriteHeader(204)
		}
	})
	mux.Handle("/", next)
	return mux
}

func (f *fakeWebDAV) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[len(f.reqs)-1]
}

// holds reports whether a lock is held, under the fixture's lock.
func (f *fakeWebDAV) holds(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.held[id]
}

func (f *fakeWebDAV) changed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.changes)
}

// TestWebDAVToolsRead: the read tools list the shares and their locks
// through the Admin API, filter and page them, and a lock's token goes as
// its id, which a member named token would have had redacted.
func TestWebDAVToolsRead(t *testing.T) {
	wd := newFakeWebDAV()
	a := toolsAssistant(t, &config.Config{}, func(o *Options) { o.API = wd.handler(fakeAdmin()) })

	out := mustRun(t, a, "webdav_shares", `{}`)
	var shares struct {
		Shares []webdavShare `json:"shares"`
		Total  int           `json:"total"`
	}
	if err := json.Unmarshal([]byte(out), &shares); err != nil || shares.Total != 1 || len(shares.Shares) != 1 ||
		shares.Shares[0].Root != "/srv/dav" || shares.Shares[0].Requests["PROPFIND"] != 7 || shares.Shares[0].PutsFailed != 1 {
		t.Fatalf("%v %s", err, out)
	}
	if got := wd.last(); got != "GET /webdav" {
		t.Errorf("%q", got)
	}
	wantErr(t, a, "webdav_shares", `{"root": "/srv/other"}`, "no WebDAV share serves")
	wantErr(t, a, "webdav_shares", `[`, "not what the tool takes")

	out = mustRun(t, a, "webdav_locks", `{}`)
	var locks struct {
		Locks []webdavLock `json:"locks"`
		Total int          `json:"total"`
	}
	if err := json.Unmarshal([]byte(out), &locks); err != nil || locks.Total != 3 || len(locks.Locks) != 3 {
		t.Fatalf("%v %s", err, out)
	}
	if locks.Locks[0].ID != davLockFinder || locks.Locks[1].ID != davLockStale || locks.Locks[2].ID != davLockCarol ||
		locks.Locks[0].Principal != "bob" || locks.Locks[1].Path != "/dav/docs" || locks.Locks[0].Expires != "2026-12-10T21:00:00Z" {
		t.Errorf("%+v", locks.Locks)
	}
	if strings.Contains(out, `"token"`) || strings.Contains(out, "password") {
		t.Errorf("a lock's token reads as a secret: %s", out)
	}
	if out := mustRun(t, a, "webdav_locks", `{"limit": 1, "offset": 0}`); strings.Count(out, `"id"`) != 1 || !strings.Contains(out, `"total":3`) {
		t.Error(out)
	}
	if out := mustRun(t, a, "webdav_locks", `{"limit": 1, "offset": 1}`); !strings.Contains(out, davLockStale) || strings.Contains(out, davLockFinder) {
		t.Error(out)
	}
	if out := mustRun(t, a, "webdav_locks", `{"offset": 9}`); strings.Contains(out, `"id"`) || !strings.Contains(out, `"total":3`) {
		t.Error(out)
	}
	out = mustRun(t, a, "webdav_locks", `{"root": "/srv/dav"}`)
	if !strings.Contains(wd.last(), "?root=%2Fsrv%2Fdav") || !strings.Contains(out, `"total":3`) {
		t.Error(out, wd.last())
	}
	if out := mustRun(t, a, "webdav_locks", `{"root": "/srv/none"}`); !strings.Contains(out, `"total":0`) || !strings.Contains(out, "no lock is held") {
		t.Error(out)
	}
	wantErr(t, a, "webdav_locks", `{"limit": 501}`, "limit is 1 to 500")
	wantErr(t, a, "webdav_locks", `{"offset": -1}`, "offset is 0 or more")

	wd.mu.Lock()
	wd.down = true
	wd.mu.Unlock()
	for _, n := range []string{"webdav_shares", "webdav_locks"} {
		wantErr(t, a, n, `{}`, "no WebDAV share")
	}
	if len(wd.changed()) != 0 {
		t.Errorf("reading changed %v", wd.changed())
	}
}

// startWebDAVChat starts an assistant on fakeConfigs over webdavBase and
// fakeWebDAV, with settings extra, whose model answers turns.
func startWebDAVChat(t *testing.T, extra string, turns ...fakeapi.Turn) (*propFixture, *fakeWebDAV) {
	t.Helper()
	cfgs := newFakeConfigs(webdavBase)
	wd := newFakeWebDAV()
	sc := &script{turns: turns}
	f := startChat(t, extra, sc.next, func(o *Options) { o.API = wd.handler(cfgs.handler()) })
	return &propFixture{chatFixture: f, cfgs: cfgs, sc: sc}, wd
}

// TestWebDAVProposal: removing the locks a crashed client left is proposed
// in a chat, changes nothing until applied, and runs as the person who
// applies it; a lock that went meanwhile is counted, and a failure leaves
// the rest done.
func TestWebDAVProposal(t *testing.T) {
	turns := []fakeapi.Turn{
		{Calls: []fakeapi.Call{
			call("p1", ToolWebDAVUnlockPropose, `{"summary": "Remove the stale lock on docs", "locks": ["`+davLockStale+`"]}`),
		}},
		{Text: "Proposed: remove alice's stale lock on /dav/docs."},
	}
	f, wd := startWebDAVChat(t, `"default_level": "apply"`, turns...)
	s := f.chat(`{"message": "remove alice's stale lock on docs"}`)
	if s.end == nil {
		t.Fatal(s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || res[0].Error || !strings.Contains(res[0].Content, davLockStale) || !strings.Contains(res[0].Content, "alice") {
		t.Fatalf("%+v", res)
	}
	if got := wd.changed(); len(got) != 0 {
		t.Fatalf("proposing changed %v", got)
	}
	conv := s.end.Conversation
	_, v, body := f.view(conv)
	if v == nil || !v.Valid || v.Kind != "" || len(v.Media) != 1 || v.Media[0].Op != WebDAVUnlock ||
		len(v.Media[0].Locks) != 1 || v.Media[0].Locks[0].ID != davLockStale || v.Media[0].Locks[0].Path != "/dav/docs" ||
		v.Media[0].Locks[0].Principal != "alice" || v.Media[0].Root != "/srv/dav" {
		t.Fatalf("%s", body)
	}
	st, out := f.applyMedia(conv, v)
	if st != 200 || out.Outcome != OutcomeApplied || len(out.Media) != 1 || !strings.Contains(string(out.Media[0].Result), `"unlocked":1`) {
		t.Fatalf("%d %s", st, out.raw)
	}
	if got := wd.changed(); !slices.Equal(got, []string{`DELETE /webdav/locks/` + davLockStale + ` ada`}) {
		t.Errorf("%q", got)
	}
	if e := f.audit(""); e[0].Kind != AuditApply || e[0].Outcome != OutcomeApplied {
		t.Errorf("%+v", e[0])
	}

	// Two locks in one step: one removed, one the API refuses, the step
	// partial with the other done.
	r := f.tool("", ToolWebDAVUnlockPropose, `{"summary": "Remove two", "locks": ["`+davLockFinder+`","`+davLockCarol+`"]}`)
	if r.Error {
		t.Fatalf("%+v", r)
	}
	conv = r.Conversation
	wd.mu.Lock()
	wd.fail["DELETE /webdav/locks/"+davLockCarol] = 503
	wd.mu.Unlock()
	_, v, body = f.view(conv)
	if v == nil || !v.Valid || len(v.Media[0].Locks) != 2 {
		t.Fatalf("%s", body)
	}
	st, out = f.applyMedia(conv, v)
	if st != 200 || out.Outcome != OutcomePartial || out.Media[0].Error != "scripted failure" ||
		!strings.Contains(string(out.Media[0].Result), `"unlocked":1`) || !strings.Contains(string(out.Media[0].Result), `"unlocked_already":0`) {
		t.Fatalf("%d %s", st, out.raw)
	}
	if !wd.holds(davLockCarol) || wd.holds(davLockFinder) {
		t.Errorf("the locks after the apply: %v", wd.held)
	}
	if len(f.cfgs.changed()) != 0 {
		t.Errorf("the webdav steps changed the config: %v", f.cfgs.changed())
	}
}

// TestWebDAVProposeChecks: each WebDAV step is checked on the locks held
// now, and one that is wrong is refused, saying why, and not added.
func TestWebDAVProposeChecks(t *testing.T) {
	f, wd := startWebDAVChat(t, `"default_level": "apply"`)
	sum := `"summary": "x", `
	for _, c := range []struct{ args, err string }{
		{`{"summary": "x"}`, "locks are 1 to 100"},
		{`{` + sum + `"locks": []}`, "locks are 1 to 100"},
		{`{` + sum + `"locks": ["not-a-lock"]}`, "as urn:uuid"},
		{`{` + sum + `"locks": ["urn:uuid:../../x"]}`, "no space, slash or angle bracket"},
		{`{` + sum + `"locks": ["urn:uuid:99999999-9999-9999-9999-999999999999"]}`, "none of the locks named is held now"},
		{`{` + sum + `"locks": ["` + davLockStale + `", "` + davLockStale + `"]}`, "named twice"},
	} {
		if r := f.tool("", ToolWebDAVUnlockPropose, c.args); !r.Error || !strings.Contains(r.Text, c.err) {
			t.Errorf("%s: %+v, want %q", c.args, r, c.err)
		}
	}
	r := f.tool("", ToolWebDAVUnlockPropose, `{"summary": "Remove it", "locks": ["`+davLockStale+`"]}`)
	if r.Error {
		t.Fatalf("%+v", r)
	}
	if r2 := f.tool(r.Conversation, ToolWebDAVUnlockPropose, `{"summary": "Again", "locks": ["`+davLockStale+`"]}`); !r2.Error || !strings.Contains(r2.Text, "removes the lock "+davLockStale+" already") {
		t.Errorf("%+v", r2)
	}
	// A lock the API no longer holds when the step is checked again: the
	// proposal is not valid, and says it.
	wd.mu.Lock()
	delete(wd.held, davLockStale)
	wd.mu.Unlock()
	if _, v, body := f.view(r.Conversation); v == nil || v.Valid {
		t.Fatalf("a step on a lock gone checks: %s", body)
	}
	if len(wd.changed()) != 0 {
		t.Errorf("proposing changed %v", wd.changed())
	}
}

// TestWebDAVToolsServed: the read tools go to a read token, the propose one
// to a propose token only, in their own group, and a manager reads a
// member's shares and locks.
func TestWebDAVToolsServed(t *testing.T) {
	f, _ := startWebDAVChat(t, "")
	names := func(level string) []string {
		var out []string
		for _, t := range f.a.ExternalTools(level) {
			out = append(out, t.Name)
		}
		return out
	}
	read, propose := names(config.AssistantRead), names(config.AssistantPropose)
	for _, n := range []string{"webdav_shares", "webdav_locks"} {
		if !slices.Contains(read, n) || !slices.Contains(memberTools, n) {
			t.Errorf("read lacks %s", n)
		}
		if tl := f.a.Registry().Tool(n); tl == nil || tl.Group != GroupWebDAV {
			t.Errorf("%s: %+v", n, tl)
		}
	}
	if slices.Contains(read, ToolWebDAVUnlockPropose) || !slices.Contains(propose, ToolWebDAVUnlockPropose) {
		t.Errorf("%s: %v %v", ToolWebDAVUnlockPropose, read, propose)
	}
	if tl := f.a.Registry().Tool(ToolWebDAVUnlockPropose); tl == nil || tl.Group != GroupWebDAV {
		t.Errorf("%s: %+v", ToolWebDAVUnlockPropose, tl)
	}
}
