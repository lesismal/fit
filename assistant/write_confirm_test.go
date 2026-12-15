package assistant

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/lesismal/fit/assistant/internal/fakeapi"
	"github.com/lesismal/fit/config"
)

// writeProbe is the write tool of these tests: Prepare makes a write that
// sets a member and checks it on the fake Admin API's config, and Execute
// "saves" it by adding a config version. It stands in for config_write
// (M12-T03), which uses the same mechanism.
type writeProbe struct {
	cfgs *fakeConfigs

	mu    sync.Mutex
	runs  []string
	stale bool
}

const writeArgs = `{"summary": "Add a health route", "member": "routes", "value": "health"}`

func (p *writeProbe) tool() *Tool {
	return &Tool{Name: "test_write", Group: GroupChange, Level: config.AssistantWrite, Kind: KindWrite,
		Description: "Set a member of the config, when the person confirms it.",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"summary":{"type":"string"},"member":{"type":"string"},"value":{"type":"string"}},"required":["summary","member","value"]}`),
		Prepare: func(c *Call) (*Write, error) {
			var args struct {
				Summary string `json:"summary"`
				Member  string `json:"member"`
				Value   string `json:"value"`
			}
			if err := c.Decode(&args); err != nil {
				return nil, err
			}
			if args.Summary == "" || args.Member == "" {
				return nil, errors.New("summary and member are not empty")
			}
			cur, err := c.a.currentConfig(c.Context)
			if err != nil {
				return nil, err
			}
			diff := "--- version " + strconv.FormatUint(cur.version, 10) + "\n+++ write\n+" + args.Member + ": " + args.Value + "\n"
			return &Write{ID: newID(), Tool: "test_write", Summary: args.Summary, Created: nowMs(), Revision: 1,
				Args: append(json.RawMessage(nil), c.Args...), Members: []string{args.Member},
				Diff: map[string]string{"conf": diff, "yaml": diff, "json": diff}, Valid: true,
				BaseVersion: cur.version, BaseETag: cur.etag, Status: WritePending}, nil
		},
		Execute: func(c *Call, w *Write) (*Written, error) {
			p.mu.Lock()
			stale := p.stale
			if !stale {
				p.runs = append(p.runs, string(w.Args))
			}
			p.mu.Unlock()
			if stale {
				return nil, errWriteStale("the config changed before the write was made: read it again")
			}
			n, _ := p.cfgs.current()
			p.cfgs.set(propBase + "\n")
			return &Written{Version: n + 1, Text: jsonText(map[string]any{"version": n + 1, "members": w.Members})}, nil
		}}
}

func (p *writeProbe) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.runs)
}

// setStale has the next write fail as if the config had changed under it.
func (p *writeProbe) setStale(on bool) {
	p.mu.Lock()
	p.stale = on
	p.mu.Unlock()
}

// writeFixture is a chat fixture on fakeConfigs with the write tool, whose
// model answers sc's turns.
type writeFixture struct {
	*chatFixture
	cfgs  *fakeConfigs
	sc    *script
	probe *writeProbe
}

func startWrites(t *testing.T, extra string, turns ...fakeapi.Turn) *writeFixture {
	t.Helper()
	cfgs := newFakeConfigs(propBase)
	p := &writeProbe{cfgs: cfgs}
	sc := &script{turns: turns}
	f := startChat(t, extra, sc.next, func(o *Options) {
		o.API = cfgs.handler()
		o.Tools = append(o.Tools, p.tool())
	})
	return &writeFixture{chatFixture: f, cfgs: cfgs, sc: sc, probe: p}
}

// writeTurn is the model's answer that calls the write tool.
func writeTurn() fakeapi.Turn {
	return fakeapi.Turn{Calls: []fakeapi.Call{call("w1", "test_write", writeArgs)}}
}

// bump changes the fake config, as another user's save would.
func (f *writeFixture) bump() { f.cfgs.set(propBase + "\n") }

// audit reads the audit log as the fixture's browser.
func (f *writeFixture) audit(query string) []AuditEntry {
	f.t.Helper()
	status, body := f.do("GET", "/api/m/ai/audit"+query, "")
	var out struct {
		Entries []AuditEntry `json:"entries"`
	}
	if status != 200 || json.Unmarshal([]byte(body), &out) != nil {
		f.t.Fatalf("audit: %d %s", status, body)
	}
	return out.Entries
}

// restart makes a second assistant on the same store, as fit's restarting
// does, and reads what it loaded.
func (f *writeFixture) restart(t *testing.T) *Assistant {
	t.Helper()
	a, err := New(Options{Engine: engine(t), Settings: f.cfg.Admin.Assistant, Console: f.cfg.Admin.Console,
		Config: func() *config.Config { return f.cfg }, Store: f.store, API: f.cfgs.handler()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a
}

func writeOfAssistant(a *Assistant, user, id string) *Write {
	a.chats.mu.Lock()
	defer a.chats.mu.Unlock()
	for _, c := range a.userLocked(user).convs {
		if c.Write != nil && c.Write.ID == id {
			return c.Write.clone()
		}
	}
	return nil
}

// confirm makes a write's confirm as the fixture's browser, and returns its
// answer.
func (f *writeFixture) confirm(conv, id string, rev int, etag string) (int, writeAnswer) {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"conversation": conv, "revision": rev, "etag": etag})
	status, out := f.do("POST", "/api/m/ai/writes/"+id+"/confirm", string(body))
	var res writeAnswer
	if err := json.Unmarshal([]byte(out), &res); err != nil && status != 0 {
		f.t.Errorf("a confirm's answer is not JSON: %s", out)
	}
	return status, res
}

// cancel cancels a write as the fixture's browser.
func (f *writeFixture) cancel(conv, id string, rev int) (int, writeAnswer) {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"conversation": conv, "revision": rev})
	status, out := f.do("POST", "/api/m/ai/writes/"+id+"/cancel", string(body))
	var res writeAnswer
	_ = json.Unmarshal([]byte(out), &res)
	return status, res
}

// confirmEvent returns the write a chat ended on, failing the test when it
// did not end with one confirm event.
func confirmEvent(t *testing.T, s *sse) (string, *Write) {
	t.Helper()
	if s.end == nil {
		t.Fatalf("the chat did not end: %s", s.err)
	}
	if s.end.Reason != ReasonConfirm {
		t.Fatalf("the chat ended %q, not at a write: %s", s.end.Reason, s.types())
	}
	evs := s.of(EventConfirm)
	if len(evs) != 1 || evs[0].Write == nil {
		t.Fatalf("the confirm events: %+v", evs)
	}
	start := s.of(EventStart)
	if len(start) != 1 {
		t.Fatalf("the start events: %+v", start)
	}
	return start[0].Conversation, evs[0].Write
}

// TestWriteConfirmSavesOnce: a write that waits for the person changes
// nothing as it is prepared; the confirm event carries it, the conversation
// keeps it through a restart, and the confirm makes it exactly once, with
// the new version in the conversation and the audit log; a replay is
// refused.
func TestWriteConfirmSavesOnce(t *testing.T) {
	f := startWrites(t, `"default_level": "write"`, writeTurn(), fakeapi.Turn{Text: "Waiting for you."}, fakeapi.Turn{Text: "Saved."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	switch {
	case w.ID == "" || w.Tool != "test_write" || w.Summary != "Add a health route":
		t.Fatalf("the write: %+v", w)
	case w.Revision != 1 || w.Status != WritePending || !w.Valid || len(w.Problems) != 0:
		t.Errorf("the write: %+v", w)
	case !bytes.Contains(w.Args, []byte(`"member":"routes"`)):
		t.Errorf("the write's arguments: %s", w.Args)
	case len(w.Members) != 1 || w.Members[0] != "routes" || w.Diff["json"] == "":
		t.Errorf("the write's members and diff: %+v", w)
	case w.BaseVersion != 1 || w.BaseETag != etagOf([]byte(propBase)):
		t.Errorf("the write's base: version %d, etag %s", w.BaseVersion, w.BaseETag)
	}
	if f.probe.count() != 0 {
		t.Error("a write that waits for the person was made")
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("the config changed as the write was prepared: version %d", n)
	}
	// The write is kept with the conversation.
	c := f.conversation(conv)
	if c.Write == nil || c.Write.ID != w.ID || c.Write.Status != WritePending || c.Write.Tool != "test_write" {
		t.Fatalf("the conversation's write: %+v", c.Write)
	}
	// And in the store, so a restart still shows it.
	f.a.saveDirty()
	if kept := f.store.Section(sectionOf("ada")); !bytes.Contains(kept, []byte(w.ID)) {
		t.Errorf("the store does not keep the write: %s", kept)
	}
	a2 := f.restart(t)
	if got := writeOfAssistant(a2, "ada", w.ID); got == nil || got.Status != WritePending || got.Tool != "test_write" || got.Summary != w.Summary {
		t.Errorf("after a restart the write is %+v", got)
	}

	status, ans := f.confirm(conv, w.ID, w.Revision, w.BaseETag)
	if status != 200 || ans.Outcome != OutcomeApplied || ans.Version != 2 {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	if ans.Write == nil || ans.Write.Status != WriteApplied || ans.Write.Version != 2 {
		t.Errorf("the confirm's write: %+v", ans.Write)
	}
	if f.probe.count() != 1 {
		t.Errorf("the write was made %d times", f.probe.count())
	}
	if n, _ := f.cfgs.current(); n != 2 {
		t.Errorf("the config version after the write: %d", n)
	}
	c = f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteApplied || c.Write.Version != 2 {
		t.Errorf("the conversation's write after the confirm: %+v", c.Write)
	}
	// A replay is refused, and makes nothing.
	if status, ans := f.confirm(conv, w.ID, w.Revision, w.BaseETag); status != 409 || ans.Outcome != OutcomeRefused {
		t.Errorf("a replay: %d %+v", status, ans)
	}
	if f.probe.count() != 1 {
		t.Errorf("a replay made the write again: %d", f.probe.count())
	}
	// The audit log has the write: its user, conversation, tool, member,
	// version and result.
	entries := f.audit("?kind=write")
	if len(entries) != 1 {
		t.Fatalf("the audit log's writes: %+v", entries)
	}
	e := entries[0]
	if e.User != "ada" || e.Conversation != conv || e.Kind != AuditWrite || e.Tool != "test_write" ||
		len(e.Members) != 1 || e.Members[0] != "routes" || e.Version != 2 || e.Outcome != OutcomeApplied {
		t.Errorf("the audit entry: %+v", e)
	}
}

// TestWriteReplayRefused: a second confirm of a write makes nothing, and is
// answered 409.
func TestWriteReplayRefused(t *testing.T) {
	f := startWrites(t, `"default_level": "write"`, writeTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "Saved."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	if status, ans := f.confirm(conv, w.ID, w.Revision, w.BaseETag); status != 200 || ans.Outcome != OutcomeApplied {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	status, ans := f.confirm(conv, w.ID, w.Revision, w.BaseETag)
	if status != 409 {
		t.Fatalf("the replay: %d %+v", status, ans)
	}
	if !bytes.Contains([]byte(ans.Error), []byte("made once")) {
		t.Errorf("the replay's reason: %q", ans.Error)
	}
	if f.probe.count() != 1 {
		t.Errorf("a replay made the write again: %d", f.probe.count())
	}
	if n, _ := f.cfgs.current(); n != 2 {
		t.Errorf("a replay changed the config: version %d", n)
	}
}

// TestWriteConfirmWrongRevision: a confirm naming a revision the write does
// not have is refused 409, and makes nothing.
func TestWriteConfirmWrongRevision(t *testing.T) {
	f := startWrites(t, `"default_level": "write"`, writeTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "Saved."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	status, ans := f.confirm(conv, w.ID, w.Revision+1, w.BaseETag)
	if status != 409 || ans.Outcome != OutcomeRefused {
		t.Fatalf("the wrong revision: %d %+v", status, ans)
	}
	if !strings.Contains(ans.Error, "changed since it was confirmed") {
		t.Errorf("the wrong revision's reason: %q", ans.Error)
	}
	if f.probe.count() != 0 {
		t.Error("a write with a wrong revision was made")
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a write with a wrong revision changed the config: version %d", n)
	}
	if c := f.conversation(conv); c.Write == nil || c.Write.Status != WritePending {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
}

// TestWriteConfirmWrongETag: a confirm naming an ETag the write was not
// checked on is refused 409, and makes nothing.
func TestWriteConfirmWrongETag(t *testing.T) {
	f := startWrites(t, `"default_level": "write"`, writeTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "Saved."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	status, ans := f.confirm(conv, w.ID, w.Revision, etagOf([]byte(propBase+"\n")))
	if status != 409 || ans.Outcome != OutcomeRefused {
		t.Fatalf("the wrong ETag: %d %+v", status, ans)
	}
	if !strings.Contains(ans.Error, "ETag is not the one") {
		t.Errorf("the wrong ETag's reason: %q", ans.Error)
	}
	if f.probe.count() != 0 {
		t.Error("a write with a wrong ETag was made")
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a write with a wrong ETag changed the config: version %d", n)
	}
	if c := f.conversation(conv); c.Write == nil || c.Write.Status != WritePending {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
}

// TestWriteBelowLevelDecide: a write prepared at the write level is neither
// confirmed nor cancelled once the user's level is below write: both are
// answered 403, and the write stays pending with nothing changed.
func TestWriteBelowLevelDecide(t *testing.T) {
	f := startWrites(t, `"default_level": "write"`, writeTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "Saved."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	// The write was made at the write level; the level drops to apply.
	f.a.mu.Lock()
	f.a.settings.Users = []config.AssistantUser{{Username: "ada", Level: config.AssistantApply}}
	f.a.mu.Unlock()
	status, ans := f.confirm(conv, w.ID, w.Revision, w.BaseETag)
	if status != 403 || !strings.Contains(ans.Error, "ada's level is apply") || !strings.Contains(ans.Error, "confirms a write") {
		t.Fatalf("a confirm below the write level: %d %+v", status, ans)
	}
	if status, ans := f.cancel(conv, w.ID, w.Revision); status != 403 || !strings.Contains(ans.Error, "cancels a write") {
		t.Fatalf("a cancel below the write level: %d %+v", status, ans)
	}
	if f.probe.count() != 0 {
		t.Error("a write below the write level was made")
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a write below the write level changed the config: version %d", n)
	}
	if c := f.conversation(conv); c.Write == nil || c.Write.Status != WritePending {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
}

// TestWriteSettleReplacesStoredWrite: a settled write is a new object in the
// conversation, never a change to the one the store's saver and the
// conversation's reader encode outside a.chats.mu (the data race review
// found); the old object stays as it was.
func TestWriteSettleReplacesStoredWrite(t *testing.T) {
	f := startWrites(t, `"default_level": "write"`, writeTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "Saved."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	f.a.chats.mu.Lock()
	stored := f.a.userLocked("ada").conversation(conv).Write
	f.a.chats.mu.Unlock()
	if stored == nil || stored.ID != w.ID {
		t.Fatalf("the stored write: %+v", stored)
	}
	if status, ans := f.confirm(conv, w.ID, w.Revision, w.BaseETag); status != 200 || ans.Outcome != OutcomeApplied {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	if stored.Status != WritePending || stored.Version != 0 || stored.Result != "" || stored.Error != "" {
		t.Errorf("the stored write was changed in place: %+v", stored)
	}
	f.a.chats.mu.Lock()
	now := f.a.userLocked("ada").conversation(conv).Write
	f.a.chats.mu.Unlock()
	if now == nil || now.Status != WriteApplied || now.Version != 2 {
		t.Errorf("the conversation's write after the confirm: %+v", now)
	}
	if now == stored {
		t.Error("the conversation kept the write object that was settled in place")
	}
}

// TestWriteConfirmConcurrent: two confirms of one write make it once: one
// answers 200, the other 409.
func TestWriteConfirmConcurrent(t *testing.T) {
	f := startWrites(t, `"default_level": "write"`, writeTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "Saved."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	body, _ := json.Marshal(map[string]any{"conversation": conv, "revision": w.Revision, "etag": w.BaseETag})
	var wg sync.WaitGroup
	statuses := make([]int, 2)
	for i := range statuses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			statuses[i], _ = f.do("POST", "/api/m/ai/writes/"+w.ID+"/confirm", string(body))
		}(i)
	}
	wg.Wait()
	ok, refused := 0, 0
	for _, status := range statuses {
		switch status {
		case 200:
			ok++
		case 409:
			refused++
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("the concurrent confirms: %v", statuses)
	}
	if f.probe.count() != 1 {
		t.Errorf("the write was made %d times", f.probe.count())
	}
	if n, _ := f.cfgs.current(); n != 2 {
		t.Errorf("the config version: %d", n)
	}
}

// TestWriteCancelChangesNothing: a cancel drops the write and changes
// nothing, and a confirm after it is refused.
func TestWriteCancelChangesNothing(t *testing.T) {
	f := startWrites(t, `"default_level": "write"`, writeTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "Fine."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	status, ans := f.cancel(conv, w.ID, w.Revision)
	if status != 200 || ans.Outcome != OutcomeCancelled {
		t.Fatalf("the cancel: %d %+v", status, ans)
	}
	if ans.Write == nil || ans.Write.Status != WriteCancelled {
		t.Errorf("the cancel's write: %+v", ans.Write)
	}
	if f.probe.count() != 0 {
		t.Error("a cancelled write was made")
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a cancel changed the config: version %d", n)
	}
	c := f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteCancelled {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
	if status, ans := f.confirm(conv, w.ID, w.Revision, w.BaseETag); status != 409 || ans.Outcome != OutcomeRefused {
		t.Errorf("a confirm after the cancel: %d %+v", status, ans)
	}
	if f.probe.count() != 0 {
		t.Error("a confirm after the cancel made the write")
	}
	entries := f.audit("?kind=write")
	if len(entries) != 1 || entries[0].Outcome != OutcomeCancelled || entries[0].Tool != "test_write" {
		t.Errorf("the audit log's writes: %+v", entries)
	}
}

// TestWriteExpiresWhenConfigChanges: a write whose config changed since it
// was checked is refused with the reason, nothing is saved, and the write
// expires; the model hears why.
func TestWriteExpiresWhenConfigChanges(t *testing.T) {
	f := startWrites(t, `"default_level": "write"`, writeTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "I read it again."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	f.bump() // another save, as a version 2
	status, ans := f.confirm(conv, w.ID, w.Revision, w.BaseETag)
	if status != 412 || ans.Outcome != OutcomeExpired {
		t.Fatalf("the expired confirm: %d %+v", status, ans)
	}
	if !bytes.Contains([]byte(ans.Error), []byte("changed")) || !bytes.Contains([]byte(ans.Error), []byte("version 1 is now 2")) {
		t.Errorf("the expired confirm's reason: %q", ans.Error)
	}
	if f.probe.count() != 0 {
		t.Error("an expired write was made")
	}
	if n, _ := f.cfgs.current(); n != 2 {
		t.Errorf("an expired write changed the config: version %d", n)
	}
	c := f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteExpired || c.Write.Error == "" {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
	entries := f.audit("?kind=write")
	if len(entries) != 1 || entries[0].Outcome != OutcomeExpired || entries[0].Version != 1 {
		t.Errorf("the audit log's writes: %+v", entries)
	}
	// The model is told, on the conversation's next call.
	f.sc.turns, f.sc.n = []fakeapi.Turn{{Text: "I read it again."}}, 0
	if s := f.chat(`{"conversation": "` + conv + `", "message": "again"}`); s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	reqs := f.model.Requests()
	if sys := fakeapi.System(reqs[len(reqs)-1]); !bytes.Contains([]byte(sys), []byte("was not saved")) {
		t.Errorf("the model was not told the write expired: %s", sys)
	}
}

// TestWriteExecuteStale: a write whose Execute finds the config changed
// under it (errWriteStale) is not saved, is answered 412, and expires, as
// one whose ETag the confirm itself finds stale.
func TestWriteExecuteStale(t *testing.T) {
	f := startWrites(t, `"default_level": "write"`, writeTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "I will read it again."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	f.probe.setStale(true)
	status, ans := f.confirm(conv, w.ID, w.Revision, w.BaseETag)
	if status != 412 || ans.Outcome != OutcomeExpired || !bytes.Contains([]byte(ans.Error), []byte("read it again")) {
		t.Fatalf("the stale confirm: %d %+v", status, ans)
	}
	if f.probe.count() != 0 {
		t.Error("a stale write was made")
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a stale write changed the config: version %d", n)
	}
	c := f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteExpired {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
	entries := f.audit("?kind=write")
	if len(entries) != 1 || entries[0].Outcome != OutcomeExpired {
		t.Errorf("the audit log's writes: %+v", entries)
	}
}

// TestWriteBelowLevelRefused: a call of a write tool by a user whose level is
// below write is not run, and the model is told the level it needs.
func TestWriteBelowLevelRefused(t *testing.T) {
	f := startWrites(t, `"default_level": "edit"`, writeTurn(), fakeapi.Turn{Text: "I cannot save that."})
	s := f.chat(`{"message": "add a health route"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	if len(s.of(EventConfirm)) != 0 {
		t.Error("a write below the write level asked for a confirmation")
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error {
		t.Fatalf("the call's result: %+v", res)
	}
	for _, want := range []string{"ada's level is edit", "needs the level write"} {
		if !bytes.Contains([]byte(res[0].Content), []byte(want)) {
			t.Errorf("the result does not say %q: %s", want, res[0].Content)
		}
	}
	if f.probe.count() != 0 {
		t.Error("a write below the write level was made")
	}
	c := f.conversation(s.of(EventStart)[0].Conversation)
	if c.Write != nil {
		t.Errorf("a write below the write level was kept: %+v", c.Write)
	}
	if fakeapi.HasTool(f.model.Requests()[0], "test_write") {
		t.Error("a write tool is offered below the write level")
	}
}

// TestWriteConfirmWritesIgnored: a settings document that still says
// confirm_writes false no longer turns confirmation off: a write waits for
// the person, changes nothing until the confirm, and the confirm makes it
// exactly once, with the audit log's record.
func TestWriteConfirmWritesIgnored(t *testing.T) {
	f := startWrites(t, `"users": [{"username": "ada", "level": "write", "confirm_writes": false}]`,
		writeTurn(), fakeapi.Turn{Text: "Saved."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	if f.probe.count() != 0 {
		t.Errorf("the write was made %d times before the confirm", f.probe.count())
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("the config version before the confirm: %d", n)
	}
	status, ans := f.confirm(conv, w.ID, w.Revision, w.BaseETag)
	if status != 200 || ans.Outcome != OutcomeApplied || ans.Version != 2 {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	if f.probe.count() != 1 {
		t.Errorf("the write was made %d times", f.probe.count())
	}
	if n, _ := f.cfgs.current(); n != 2 {
		t.Errorf("the config version: %d", n)
	}
	c := f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteApplied {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
	entries := f.audit("?kind=write")
	if len(entries) != 1 || entries[0].Outcome != OutcomeApplied || entries[0].Version != 2 || entries[0].Tool != "test_write" {
		t.Errorf("the audit log's writes: %+v", entries)
	}
}
