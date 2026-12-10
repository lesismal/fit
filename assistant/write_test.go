package assistant

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/lesismal/fit/assistant/internal/fakeapi"
	"github.com/lesismal/fit/config"
)

// TestWriteLevelSetting: the Settings page offers the write level and the
// writes-without-confirmation switch; saved, both are in the store and in
// use at once, and a settings document saved before confirm_writes existed
// reads it as on.
func TestWriteLevelSetting(t *testing.T) {
	st := &memStore{}
	f := start(t, loadConfig(t, `{"providers": [{"name": "p", "kind": "ollama", "models": [{"name": "m"}]}]}`), st)
	b := f.settings()
	if !slices.Contains(b.Levels, config.AssistantWrite) {
		t.Fatalf("the levels the page offers: %v", b.Levels)
	}
	if got := f.a.Level(f.a.Settings(), "ada"); got != config.AssistantEdit {
		t.Fatalf("ada's level before: %s", got)
	}
	settings := `{"providers": [{"name": "p", "kind": "ollama", "models": [{"name": "m"}]}], "users": [{"username": "ada", "level": "write", "confirm_writes": false}]}`
	status, body := f.do("PUT", "/api/m/ai/settings", `{"settings": `+settings+`, "version": "`+b.Version+`"}`)
	if status != 200 {
		t.Fatalf("PUT: %d %s", status, body)
	}
	// The next call checks the settings saved. / 下一次调用按新保存的设置检查。
	if got := f.a.Level(f.a.Settings(), "ada"); got != config.AssistantWrite {
		t.Errorf("ada's level after: %s", got)
	}
	if f.a.Settings().ConfirmWrites("ada") {
		t.Error("a write user still waits for a confirmation")
	}
	if status, body := f.do("GET", "/api/m/ai/tools", ""); status != 200 || !strings.Contains(body, `"level":"write"`) {
		t.Errorf("the tools of the next call: %d %s", status, body)
	}
	// The store keeps both, and a restart uses them. / store 保存两者，重启后仍使用。
	var k kept
	_ = json.Unmarshal(st.Section(Section), &k)
	if !strings.Contains(string(k.Settings), `"confirm_writes":false`) || !strings.Contains(string(k.Settings), `"level":"write"`) {
		t.Errorf("the store: %s", k.Settings)
	}
	a, err := New(Options{Engine: engine(t), Settings: f.cfg.Admin.Assistant, Console: f.cfg.Admin.Console,
		Config: func() *config.Config { return f.cfg }, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.Level(a.Settings(), "ada") != config.AssistantWrite || a.Settings().ConfirmWrites("ada") {
		t.Errorf("after a restart: %s %v", a.Level(a.Settings(), "ada"), a.Settings().ConfirmWrites("ada"))
	}
}

// TestConfirmWritesFromOldStore: a store saved before confirm_writes
// existed has no such member, and its write user's changes wait for the
// person.
func TestConfirmWritesFromOldStore(t *testing.T) {
	st := &memStore{sec: map[string][]byte{Section: []byte(`{"settings": {"providers": [{"name": "p", "kind": "ollama", "models": [{"name": "m"}]}],
		"users": [{"username": "ada", "level": "write"}]}, "enabled": true}`)}}
	cfg := loadConfig(t, `null`)
	a, err := New(Options{Engine: engine(t), Console: cfg.Admin.Console, Config: func() *config.Config { return cfg }, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if got := a.Level(a.Settings(), "ada"); got != config.AssistantWrite {
		t.Fatalf("ada's level: %s", got)
	}
	if !a.Settings().ConfirmWrites("ada") {
		t.Error("a setting without confirm_writes does not wait for the person")
	}
}

// TestWriteLevelApplies: a write user passes every gate an apply user
// passes: the proposal it sees can be applied, it applies another user's,
// and it reads every user's pending proposals.
func TestWriteLevelApplies(t *testing.T) {
	addRoute := `{"summary": "Add /health", "ops": [{"op": "add", "path": "/routes/-", "value": {"handler": {"module": "respond", "params": {"body": "ok"}}}}]}`
	f := startProposals(t, `"users": [{"username": "ada", "level": "write"}, {"username": "bob", "level": "propose"}]`)
	conv, v := f.proposeIn(t, call("a", ToolConfigPropose, addRoute))
	if !v.CanApply || v.Level != config.AssistantWrite {
		t.Fatalf("ada's proposal: can_apply %v, level %s", v.CanApply, v.Level)
	}
	if status, out := f.applyIt(conv, v); status != 200 || out.Version != 2 {
		t.Fatalf("a write user applies: %d %s", status, out.raw)
	}
	// bob, a propose user, leaves one, which ada reads and applies.
	f.sc.mu.Lock()
	f.sc.turns, f.sc.n = []fakeapi.Turn{{Calls: []fakeapi.Call{call("b", ToolConfigPropose, addRoute)}}, {Text: "Proposed."}}, 0
	f.sc.mu.Unlock()
	s := f.as("bob").chat(`{"message": "add it"}`)
	if s.end == nil {
		t.Fatalf("%s", s.err)
	}
	bconv := s.of(EventStart)[0].Conversation
	status, body := f.do("GET", "/api/m/ai/proposals/"+bconv+"?user=bob", "")
	if status != 200 || !strings.Contains(body, `"can_apply":true`) || !strings.Contains(body, `"level":"write"`) {
		t.Fatalf("ada reads bob's: %d %s", status, body)
	}
	var got struct{ Proposal *ProposalView }
	_ = json.Unmarshal([]byte(body), &got)
	status, out := f.applyIt(bconv, got.Proposal)
	if status != 200 || out.Outcome != OutcomeApplied || out.Version != 3 {
		t.Fatalf("ada applies bob's: %d %s", status, out.raw)
	}
	if status, list := f.do("GET", "/api/m/ai/proposals", ""); status != 200 || !strings.Contains(list, `"level":"write"`) {
		t.Errorf("the proposals list: %d %s", status, list)
	}
}
