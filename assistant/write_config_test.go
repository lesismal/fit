package assistant

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lesismal/fit/assistant/internal/fakeapi"
)

// configWriteTurn is the model's answer that calls config_write to add a
// health route.
func configWriteTurn() fakeapi.Turn {
	return fakeapi.Turn{Calls: []fakeapi.Call{call("w1", ToolConfigWrite,
		`{"summary": "Add a health route", "ops": [{"op": "add", "path": "/routes/-", "value": {"name": "health", "match": {"path": ["/health"]}, "handler": {"module": "respond", "params": {"body": "ok"}}}}]}`)}}
}

// confirmWrite confirms the write as the fixture's browser.
func (f *propFixture) confirmWrite(conv string, w *Write) (int, writeAnswer) {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"conversation": conv, "revision": w.Revision, "etag": w.BaseETag})
	status, out := f.do("POST", "/api/m/ai/writes/"+w.ID+"/confirm", string(body))
	var res writeAnswer
	if err := json.Unmarshal([]byte(out), &res); err != nil && status != 0 {
		f.t.Errorf("a confirm's answer is not JSON: %s", out)
	}
	return status, res
}

// cancelWrite cancels the write as the fixture's browser.
func (f *propFixture) cancelWrite(conv string, w *Write) (int, writeAnswer) {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"conversation": conv, "revision": w.Revision})
	status, out := f.do("POST", "/api/m/ai/writes/"+w.ID+"/cancel", string(body))
	var res writeAnswer
	_ = json.Unmarshal([]byte(out), &res)
	return status, res
}

// TestConfigWriteSavesAfterConfirm: config_write checks the change as fit
// validate and with a dry run, changes nothing as it runs, and the confirm
// saves it as one new version through the Admin API with If-Match; the write
// carries its members, diff and check, and the model reports the version and
// warnings.
func TestConfigWriteSavesAfterConfirm(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`, configWriteTurn(), fakeapi.Turn{Text: "Waiting for you to confirm."}, fakeapi.Turn{Text: "Saved."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	switch {
	case w.Tool != ToolConfigWrite || w.Summary != "Add a health route":
		t.Fatalf("the write: %+v", w)
	case len(w.Members) != 1 || w.Members[0] != "routes":
		t.Errorf("the write's members: %+v", w.Members)
	case !w.Valid || len(w.Problems) != 0:
		t.Errorf("the write's check: %+v", w)
	case w.Diff["json"] == "" || !strings.Contains(w.Diff["json"], "health"):
		t.Errorf("the write's json diff: %q", w.Diff["json"])
	case w.BaseVersion != 1 || w.BaseETag != etagOf([]byte(propBase)):
		t.Errorf("the write's base: version %d, etag %s", w.BaseVersion, w.BaseETag)
	}
	// The dry run checked the change through the save path and saved
	// nothing; nothing else has been written.
	changes := f.cfgs.changed()
	if len(changes) != 1 || !strings.Contains(changes[0], "dry_run=1") || !strings.Contains(changes[0], etagOf([]byte(propBase))) {
		t.Fatalf("the changes before the confirm: %v", changes)
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("the dry run saved a version: %d", n)
	}
	if res := s.of(EventToolResult); len(res) != 1 || res[0].Error || !strings.Contains(res[0].Content, "confirm") {
		t.Errorf("the write's result: %+v", res)
	}
	if !fakeapi.HasTool(f.model.Requests()[0], ToolConfigWrite) {
		t.Error("a write user is not offered config_write")
	}
	if sys := fakeapi.System(f.model.Requests()[0]); !strings.Contains(sys, "Writes: at the write level") || !strings.Contains(sys, "config_write") {
		t.Errorf("the system prompt does not say how to write: %s", sys)
	}

	status, ans := f.confirmWrite(conv, w)
	if status != 200 || ans.Outcome != OutcomeApplied || ans.Version != 2 {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	if ans.Write == nil || ans.Write.Status != WriteApplied || ans.Write.Version != 2 {
		t.Errorf("the confirm's write: %+v", ans.Write)
	}
	if n, data := f.cfgs.current(); n != 2 || !bytes.Contains(data, []byte(`"health"`)) || !bytes.Contains(data, []byte(propSecret)) {
		t.Errorf("the saved config: version %d, %s", n, data)
	}
	changes = f.cfgs.changed()
	if len(changes) != 2 || !strings.Contains(changes[0], "dry_run=1") || strings.Contains(changes[1], "dry_run=1") ||
		!strings.Contains(changes[1], "members=routes") || !strings.Contains(changes[1], etagOf([]byte(propBase))) {
		t.Errorf("the save: %v", changes)
	}
	c := f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteApplied || c.Write.Version != 2 {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
	if c.Write != nil && (!strings.Contains(c.Write.Result, `"version":2`) || !strings.Contains(c.Write.Result, "a warning")) {
		t.Errorf("the write's result: %q", c.Write.Result)
	}
	entries := f.audit("?kind=write")
	if len(entries) != 1 || entries[0].Outcome != OutcomeApplied || entries[0].Version != 2 || entries[0].Tool != ToolConfigWrite ||
		len(entries[0].Members) != 1 || entries[0].Members[0] != "routes" {
		t.Errorf("the audit log's writes: %+v", entries)
	}
	// The model hears the save on the conversation's next call.
	f.sc.turns, f.sc.n = []fakeapi.Turn{{Text: "It is saved."}}, 0
	if s := f.chat(`{"conversation": "` + conv + `", "message": "thanks"}`); s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	reqs := f.model.Requests()
	if sys := fakeapi.System(reqs[len(reqs)-1]); !strings.Contains(sys, "saved as config version 2") {
		t.Errorf("the model was not told the version: %s", sys)
	}
}

// TestConfigWriteCancel: a cancel drops a config_write and saves nothing.
func TestConfigWriteCancel(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`, configWriteTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "Fine."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	status, ans := f.cancelWrite(conv, w)
	if status != 200 || ans.Outcome != OutcomeCancelled {
		t.Fatalf("the cancel: %d %+v", status, ans)
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a cancelled write saved a version: %d", n)
	}
	if got := f.cfgs.changed(); len(got) != 1 || !strings.Contains(got[0], "dry_run=1") {
		t.Errorf("a cancelled write saved: %v", got)
	}
	c := f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteCancelled {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
	if status, ans := f.confirmWrite(conv, w); status != 409 || ans.Outcome != OutcomeRefused {
		t.Errorf("a confirm after the cancel: %d %+v", status, ans)
	}
}

// TestConfigWriteExpires: a config_write whose config changed since it was
// checked is refused 412, saved nowhere, and the model is told to read it
// again.
func TestConfigWriteExpires(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`, configWriteTurn(), fakeapi.Turn{Text: "Waiting."}, fakeapi.Turn{Text: "I read it again."})
	s := f.chat(`{"message": "add a health route"}`)
	conv, w := confirmEvent(t, s)
	f.cfgs.set(propBase + "\n") // another save, as version 2
	status, ans := f.confirmWrite(conv, w)
	if status != 412 || ans.Outcome != OutcomeExpired {
		t.Fatalf("the expired confirm: %d %+v", status, ans)
	}
	if !strings.Contains(ans.Error, "changed") || !strings.Contains(ans.Error, "read it again") {
		t.Errorf("the expired confirm's reason: %q", ans.Error)
	}
	if n, data := f.cfgs.current(); n != 2 || !bytes.Equal(data, []byte(propBase+"\n")) {
		t.Errorf("an expired write saved: version %d, %s", n, data)
	}
	if got := f.cfgs.changed(); len(got) != 1 || !strings.Contains(got[0], "dry_run=1") {
		t.Errorf("an expired write saved: %v", got)
	}
	c := f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteExpired {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
	f.sc.turns, f.sc.n = []fakeapi.Turn{{Text: "I read it again."}}, 0
	if s := f.chat(`{"conversation": "` + conv + `", "message": "again"}`); s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	reqs := f.model.Requests()
	if sys := fakeapi.System(reqs[len(reqs)-1]); !strings.Contains(sys, "was not saved") {
		t.Errorf("the model was not told the write expired: %s", sys)
	}
}

// TestConfigWriteValidationFails: a change fit validate refuses is not saved,
// and the error names each path; nothing was checked through the Admin API.
func TestConfigWriteValidationFails(t *testing.T) {
	bad := `{"summary": "Break the listeners", "members": {"listeners": "nope"}}`
	f := startProposals(t, `"default_level": "write"`,
		fakeapi.Turn{Calls: []fakeapi.Call{call("w1", ToolConfigWrite, bad)}}, fakeapi.Turn{Text: "It does not check."})
	s := f.chat(`{"message": "break the listeners"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !strings.Contains(res[0].Content, "does not check") || !strings.Contains(res[0].Content, "listeners") {
		t.Fatalf("the call's result: %+v", res)
	}
	if len(s.of(EventConfirm)) != 0 {
		t.Error("a change that does not check asked for a confirmation")
	}
	if got := f.cfgs.changed(); len(got) != 0 {
		t.Errorf("a change that does not check reached the Admin API: %v", got)
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a change that does not check saved a version: %d", n)
	}
	if c := f.conversation(s.of(EventStart)[0].Conversation); c.Write != nil {
		t.Errorf("a change that does not check was kept: %+v", c.Write)
	}
}

// TestConfigWriteDryRunRefused: a change fit validate accepts but the Admin
// API's dry run refuses is not saved, and the error names each path the API
// reported.
func TestConfigWriteDryRunRefused(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`, configWriteTurn(), fakeapi.Turn{Text: "It was refused."})
	f.cfgs.fail = 400
	s := f.chat(`{"message": "add a health route"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !strings.Contains(res[0].Content, "does not check") ||
		!strings.Contains(res[0].Content, "listeners[0].address: address in use") {
		t.Fatalf("the call's result: %+v", res)
	}
	if len(s.of(EventConfirm)) != 0 {
		t.Error("a change the dry run refused asked for a confirmation")
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a change the dry run refused saved a version: %d", n)
	}
}

// TestConfigWriteLowLevel: a user below the write level is offered no
// config_write; a call of it is refused, and says the level it needs.
func TestConfigWriteLowLevel(t *testing.T) {
	f := startProposals(t, `"default_level": "edit"`, configWriteTurn(), fakeapi.Turn{Text: "I cannot save that."})
	s := f.chat(`{"message": "add a health route"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !strings.Contains(res[0].Content, "ada's level is edit") ||
		!strings.Contains(res[0].Content, "needs the level write") {
		t.Fatalf("the call's result: %+v", res)
	}
	if fakeapi.HasTool(f.model.Requests()[0], ToolConfigWrite) {
		t.Error("config_write is offered below the write level")
	}
	if sys := fakeapi.System(f.model.Requests()[0]); strings.Contains(sys, "Writes: at the write level") {
		t.Error("the write prompt is shown below the write level")
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a call below the write level saved a version: %d", n)
	}
	if c := f.conversation(s.of(EventStart)[0].Conversation); c.Write != nil {
		t.Errorf("a call below the write level was kept: %+v", c.Write)
	}
}

// TestConfigWriteWithoutConfirm: with confirmations off, config_write saves
// at once, with no confirm event, and the result has the new version, the
// warnings and the diff.
func TestConfigWriteWithoutConfirm(t *testing.T) {
	f := startProposals(t, `"users": [{"username": "ada", "level": "write", "confirm_writes": false}]`,
		configWriteTurn(), fakeapi.Turn{Text: "Saved."})
	s := f.chat(`{"message": "add a health route"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	if len(s.of(EventConfirm)) != 0 {
		t.Error("a write with confirmations off sent a confirm event")
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || res[0].Error {
		t.Fatalf("the call's result: %+v", res)
	}
	for _, want := range []string{`"version":2`, "a warning", `"diff"`} {
		if !strings.Contains(res[0].Content, want) {
			t.Errorf("the result does not hold %q: %s", want, res[0].Content)
		}
	}
	if n, data := f.cfgs.current(); n != 2 || !bytes.Contains(data, []byte(`"health"`)) {
		t.Errorf("the saved config: version %d, %s", n, data)
	}
	if c := f.conversation(s.of(EventStart)[0].Conversation); c.Write != nil {
		t.Errorf("a write with confirmations off was kept: %+v", c.Write)
	}
	entries := f.audit("?kind=write")
	if len(entries) != 1 || entries[0].Outcome != OutcomeApplied || entries[0].Version != 2 {
		t.Errorf("the audit log's writes: %+v", entries)
	}
}
