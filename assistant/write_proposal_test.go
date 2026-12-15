package assistant

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/lesismal/fit/assistant/internal/fakeapi"
)

// proposalAddRoute is a config_propose (or config_write) change that adds a
// health route.
const proposalAddRoute = `{"summary": "Add a health route", "ops": [{"op": "add", "path": "/routes/-", "value": {"name": "health", "match": {"path": ["/health"]}, "handler": {"module": "respond", "params": {"body": "ok"}}}}]}`

// proposalTurn is the model's answer that calls the write tool name.
func proposalTurn(tool, args string) fakeapi.Turn {
	return fakeapi.Turn{Calls: []fakeapi.Call{call("w1", tool, args)}}
}

// TestProposalApplySavesAfterConfirm: proposal_apply applies the conversation's
// pending proposal through the panel's own path, after the person confirms it:
// its config change as one new version, then its purge; the card has the
// proposal's members and diff; the proposal is gone and the model hears the
// version, the purges and why, and the audit log has both the apply and the
// write.
func TestProposalApplySavesAfterConfirm(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`)
	conv, v := f.proposeIn(t, call("p", ToolConfigPropose, proposalAddRoute), call("q", ToolPurgePropose, `{"summary": "Purge the cached health page", "all": true}`),
		call("m", ToolMediaScanPropose, `{"summary": "Scan the films", "library": "films"}`))
	if !v.Valid || len(v.Steps) != 3 || len(v.Media) != 1 {
		t.Fatalf("%+v", v)
	}
	f.sc.turns, f.sc.n = []fakeapi.Turn{proposalTurn(ToolProposalApply, `{}`), {Text: "Applied."}}, 0
	s := f.chat(`{"conversation": "` + conv + `", "message": "apply the proposal"}`)
	startConv, w := confirmEvent(t, s)
	if startConv != conv {
		t.Fatalf("the chat is in %s, not %s", startConv, conv)
	}
	switch {
	case w.Tool != ToolProposalApply:
		t.Fatalf("the write: %+v", w)
	case !slices.Equal(w.Members, v.Changed):
		t.Errorf("the write's members: %+v, the proposal's %+v", w.Members, v.Changed)
	case w.Diff["json"] == "" || !strings.Contains(w.Diff["json"], "health"):
		t.Errorf("the write's json diff: %q", w.Diff["json"])
	case w.BaseVersion != 1 || w.BaseETag != etagOf([]byte(propBase)):
		t.Errorf("the write's base: version %d, etag %s", w.BaseVersion, w.BaseETag)
	}
	// Nothing was applied as the write was prepared.
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("the config changed as the write was prepared: version %d", n)
	}
	if len(f.cfgs.purges) != 0 {
		t.Errorf("a purge ran as the write was prepared: %v", f.cfgs.purges)
	}
	status, ans := f.confirmWrite(conv, w)
	if status != 200 || ans.Outcome != OutcomeApplied || ans.Version != 2 {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	if ans.Write == nil || ans.Write.Status != WriteApplied || ans.Write.Version != 2 {
		t.Errorf("the confirm's write: %+v", ans.Write)
	}
	if ans.Write != nil && (!strings.Contains(ans.Write.Result, `"version":2`) || !strings.Contains(ans.Write.Result, `"purged"`)) {
		t.Errorf("the write's result: %q", ans.Write.Result)
	}
	if n, data := f.cfgs.current(); n != 2 || !bytes.Contains(data, []byte(`"health"`)) {
		t.Errorf("the applied config: version %d, %s", n, data)
	}
	if len(f.cfgs.purges) != 1 || !strings.Contains(f.cfgs.purges[0], `"all":true`) {
		t.Errorf("the purges: %v", f.cfgs.purges)
	}
	if _, gone, _ := f.view(conv); gone != nil {
		t.Errorf("the proposal is still pending: %+v", gone)
	}
	c := f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteApplied {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
	applies := f.audit("?kind=apply")
	if len(applies) != 1 || applies[0].Outcome != OutcomeApplied || applies[0].Version != 2 {
		t.Errorf("the audit log's applies: %+v", applies)
	}
	writes := f.audit("?kind=write")
	if len(writes) != 1 || writes[0].Outcome != OutcomeApplied || writes[0].Version != 2 || writes[0].Tool != ToolProposalApply {
		t.Errorf("the audit log's writes: %+v", writes)
	}
	// The model hears of it on the conversation's next call.
	f.sc.turns, f.sc.n = []fakeapi.Turn{{Text: "It is applied."}}, 0
	if s := f.chat(`{"conversation": "` + conv + `", "message": "thanks"}`); s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	reqs := f.model.Requests()
	if !fakeapi.HasTool(reqs[0], ToolProposalApply) {
		t.Error("a write user is not offered proposal_apply")
	}
	// The model hears the version, the purge's result and the media step's, the
	// confirmed path's results included, so it can report them.
	if sys := fakeapi.System(reqs[len(reqs)-1]); !strings.Contains(sys, "applied the proposal") || !strings.Contains(sys, "as config version 2") ||
		!strings.Contains(sys, "purged 2 response(s)") || !strings.Contains(sys, "media step 3 (scan) is done") {
		t.Errorf("the model was not told the results: %s", sys)
	}
}

// TestProposalApplyCancel: a cancel drops the write and applies nothing; the
// proposal is still pending and a confirm after it is refused.
func TestProposalApplyCancel(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`)
	conv, v := f.proposeIn(t, call("p", ToolConfigPropose, proposalAddRoute))
	f.sc.turns, f.sc.n = []fakeapi.Turn{proposalTurn(ToolProposalApply, `{}`), {Text: "Fine."}}, 0
	s := f.chat(`{"conversation": "` + conv + `", "message": "apply it"}`)
	_, w := confirmEvent(t, s)
	status, ans := f.cancelWrite(conv, w)
	if status != 200 || ans.Outcome != OutcomeCancelled {
		t.Fatalf("the cancel: %d %+v", status, ans)
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a cancelled write changed the config: version %d", n)
	}
	if _, still, _ := f.view(conv); still == nil || still.Revision != v.Revision {
		t.Errorf("the proposal after the cancel: %+v", still)
	}
	if status, ans := f.confirmWrite(conv, w); status != 409 || ans.Outcome != OutcomeRefused {
		t.Errorf("a confirm after the cancel: %d %+v", status, ans)
	}
}

// TestProposalApplyExpires: a write prepared on a proposal whose config moved
// on is refused 412, expires, and applies nothing; the proposal stays.
func TestProposalApplyExpires(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`)
	conv, v := f.proposeIn(t, call("p", ToolConfigPropose, proposalAddRoute))
	f.sc.turns, f.sc.n = []fakeapi.Turn{proposalTurn(ToolProposalApply, `{}`), {Text: "Waiting."}}, 0
	s := f.chat(`{"conversation": "` + conv + `", "message": "apply it"}`)
	_, w := confirmEvent(t, s)
	f.cfgs.set(propBase + "\n") // another save, as version 2
	status, ans := f.confirmWrite(conv, w)
	if status != 412 || ans.Outcome != OutcomeExpired {
		t.Fatalf("the expired confirm: %d %+v", status, ans)
	}
	// The apply path offers the stale proposal again, as the panel's would, and applies nothing.
	if !strings.Contains(ans.Error, "offered again on version 2") || !strings.Contains(ans.Error, "review it and apply again") {
		t.Errorf("the expired confirm's reason: %q", ans.Error)
	}
	if n, data := f.cfgs.current(); n != 2 || !bytes.Equal(data, []byte(propBase+"\n")) {
		t.Errorf("an expired write applied: version %d, %s", n, data)
	}
	if _, still, _ := f.view(conv); still == nil || still.Revision != v.Revision+1 || still.Stale {
		t.Errorf("the proposal after the expired write: %+v", still)
	}
	c := f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteExpired {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
}

// TestProposalApplyStaleOffersAgain: proposal_apply on a proposal whose config
// moved on offers it again on the running config, as the panel's apply would,
// and refuses the call so the model reads it again; nothing is applied.
func TestProposalApplyStaleOffersAgain(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`)
	conv, v := f.proposeIn(t, call("p", ToolConfigPropose, proposalAddRoute))
	f.cfgs.set(propBase + "\n") // another save, as version 2
	f.sc.turns, f.sc.n = []fakeapi.Turn{proposalTurn(ToolProposalApply, `{}`), {Text: "I read it again."}}, 0
	s := f.chat(`{"conversation": "` + conv + `", "message": "apply it"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !strings.Contains(res[0].Content, "offered again on version 2") ||
		!strings.Contains(res[0].Content, "read it and apply it again") {
		t.Fatalf("the call's result: %+v", res)
	}
	if len(s.of(EventConfirm)) != 0 {
		t.Error("a stale proposal asked for a confirmation")
	}
	_, now, _ := f.view(conv)
	if now == nil || now.Revision != v.Revision+1 || now.Stale || now.Version != 2 || !now.Valid {
		t.Errorf("the proposal offered again: %+v", now)
	}
	if n, data := f.cfgs.current(); n != 2 || !bytes.Equal(data, []byte(propBase+"\n")) {
		t.Errorf("a stale proposal applied: version %d, %s", n, data)
	}
	if c := f.conversation(conv); c.Write != nil {
		t.Errorf("a stale proposal was kept: %+v", c.Write)
	}
}

// TestProposalApplyInvalid: proposal_apply on a proposal that does not check
// is refused with the panel's reason, and applies nothing.
func TestProposalApplyInvalid(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`)
	conv, v := f.proposeIn(t, call("p", ToolConfigPropose, `{"summary": "Break the route", "ops": [{"op": "remove", "path": "/routes/0/handler"}]}`))
	if v.Valid {
		t.Fatalf("%+v", v)
	}
	f.sc.turns, f.sc.n = []fakeapi.Turn{proposalTurn(ToolProposalApply, `{}`), {Text: "It does not check."}}, 0
	s := f.chat(`{"conversation": "` + conv + `", "message": "apply it"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !strings.Contains(res[0].Content, "does not check") || !strings.Contains(res[0].Content, "handler") {
		t.Fatalf("the call's result: %+v", res)
	}
	if len(s.of(EventConfirm)) != 0 {
		t.Error("a proposal that does not check asked for a confirmation")
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a proposal that does not check applied: version %d", n)
	}
	if _, still, _ := f.view(conv); still == nil || still.Valid || still.Revision != v.Revision {
		t.Errorf("the proposal after the call: %+v", still)
	}
}

// TestProposalApplyLowLevel: a user below the write level is offered no
// proposal_apply, and a call of it says the level it needs.
func TestProposalApplyLowLevel(t *testing.T) {
	f := startProposals(t, `"default_level": "apply"`, proposalTurn(ToolProposalApply, `{}`), fakeapi.Turn{Text: "I cannot apply that."})
	s := f.chat(`{"message": "apply the proposal"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !strings.Contains(res[0].Content, "ada's level is apply") ||
		!strings.Contains(res[0].Content, "needs the level write") {
		t.Fatalf("the call's result: %+v", res)
	}
	if fakeapi.HasTool(f.model.Requests()[0], ToolProposalApply) {
		t.Error("proposal_apply is offered below the write level")
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a call below the write level applied: version %d", n)
	}
}

// TestProposalApplyConfirmWritesIgnored: a settings document that still says
// confirm_writes false no longer turns confirmation off: proposal_apply waits
// for the person, applies nothing until the confirm, and the confirm applies
// it with the purge.
func TestProposalApplyConfirmWritesIgnored(t *testing.T) {
	f := startProposals(t, `"users": [{"username": "ada", "level": "write", "confirm_writes": false}]`)
	conv, v := f.proposeIn(t, call("p", ToolConfigPropose, proposalAddRoute), call("q", ToolPurgePropose, `{"summary": "Purge it", "all": true}`))
	if !v.Valid {
		t.Fatalf("%+v", v)
	}
	f.sc.turns, f.sc.n = []fakeapi.Turn{proposalTurn(ToolProposalApply, `{}`), {Text: "Applied."}}, 0
	s := f.chat(`{"conversation": "` + conv + `", "message": "apply it"}`)
	startConv, w := confirmEvent(t, s)
	if startConv != conv || w.Tool != ToolProposalApply {
		t.Fatalf("the write: in %s, not %s: %+v", startConv, conv, w)
	}
	if n, _ := f.cfgs.current(); n != 1 {
		t.Errorf("a write that waits for the person applied the config: version %d", n)
	}
	if len(f.cfgs.purges) != 0 {
		t.Errorf("a purge ran before the confirm: %v", f.cfgs.purges)
	}
	status, ans := f.confirmWrite(conv, w)
	if status != 200 || ans.Outcome != OutcomeApplied || ans.Version != 2 {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	if ans.Write != nil && (!strings.Contains(ans.Write.Result, `"version":2`) || !strings.Contains(ans.Write.Result, `"purged"`)) {
		t.Errorf("the write's result: %q", ans.Write.Result)
	}
	if n, data := f.cfgs.current(); n != 2 || !bytes.Contains(data, []byte(`"health"`)) {
		t.Errorf("the applied config: version %d, %s", n, data)
	}
	if len(f.cfgs.purges) != 1 {
		t.Errorf("the purges: %v", f.cfgs.purges)
	}
	if _, gone, _ := f.view(conv); gone != nil {
		t.Errorf("the proposal is still pending: %+v", gone)
	}
	if c := f.conversation(conv); c.Write == nil || c.Write.Status != WriteApplied {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
}
