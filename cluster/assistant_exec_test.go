package cluster

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lesismal/fit/config"
)

// TestAssistantMemberExec: admin_exec's channel to a member is gated as the
// node switcher's writes are: a viewer reads the member, an admin writes it,
// with the request's body, type and If-Match, and the manager's read-only
// document or another version of fit refuses the write, naming the member.
// Every write it sends is in the manager's audit log, as the switcher's are:
// its user, the member, the method and path, the status, Before and After,
// and the body's digest without the body; a refused one is not, and the
// entry's place is given back for the next write.
func TestAssistantMemberExec(t *testing.T) {
	f := newFixture(t, config.Cluster{MaxNodes: 8, MaxConcurrency: 4})
	f.matchDigest("sha256:00")
	pt := newPassFake(t)
	f.add(tokenInput("k", pt.srv.URL))
	f.waitUp("k")
	if _, err := f.m.SetAccess("ann", &Access{Users: []UserRoles{
		{User: "ann", Role: RoleAdmin}, {User: "opal", Role: RoleOperator}, {User: "vic", Role: RoleViewer},
		{User: "tester", Role: RoleAdmin}}}); err != nil {
		t.Fatal(err)
	}
	a := f.m.Assistant()
	apiAudits := func() []AuditEntry {
		var out []AuditEntry
		for _, e := range f.m.Audit() {
			if e.Action == ActionAPI {
				out = append(out, e)
			}
		}
		return out
	}

	// A viewer reads the member.
	status, header, body, err := a.MemberExec(t.Context(), "vic", "k", "GET", "/config", "", "", nil)
	if err != nil || status != 200 || string(body) != passConfig || header.Get("ETag") != `"v1"` {
		t.Fatalf("%d %s %v", status, body, err)
	}
	if got := apiAudits(); len(got) != 0 {
		t.Errorf("a read is in the audit log: %+v", got)
	}
	// A viewer's write is refused before it reaches the member, naming the
	// role and the member.
	n := pt.count()
	if _, _, _, err := a.MemberExec(t.Context(), "vic", "k", "PUT", "/config", "application/json", "", []byte(`{"routes":[]}`)); !IsForbidden(err) ||
		!strings.Contains(err.Error(), "role admin on the members k") {
		t.Fatalf("%v", err)
	}
	if pt.count() != n {
		t.Error("a viewer's write reached the member")
	}
	// An operator's write is refused too: a write through the manager is an
	// admin's, as the switcher's are.
	if _, _, _, err := a.MemberExec(t.Context(), "opal", "k", "PUT", "/config", "application/json", "", []byte(`{}`)); !IsForbidden(err) {
		t.Fatalf("%v", err)
	}
	if got := apiAudits(); len(got) != 0 {
		t.Errorf("a refused write is in the audit log: %+v", got)
	}
	// An admin's write goes, with the body, the type and If-Match.
	status, header, body, err = a.MemberExec(t.Context(), "ann", "k", "PUT", "/config", "application/json", `"v1"`, []byte(`{"routes":[]}`))
	if err != nil || status != 200 || !strings.Contains(string(body), `"version":2`) || header.Get("ETag") != `"v2"` {
		t.Fatalf("%d %s %v", status, body, err)
	}
	r, b := pt.last()
	if r.Method != "PUT" || r.URL.Path != "/config" || b != `{"routes":[]}` || r.Header.Get("If-Match") != `"v1"` || r.Header.Get("Content-Type") != "application/json" {
		t.Errorf("%v %q", r, b)
	}
	// The write is in the audit log: its user, the member, the method and
	// path, the status, the versions and the body's digest, never the body.
	got := f.audits(1)
	if len(got) != 1 {
		t.Fatalf("the audit log's writes: %+v", got)
	}
	if e := got[0]; e.User != "ann" || e.Node != "k" || e.Action != ActionAPI || e.Outcome != AuditOK ||
		e.Detail != "admin_exec: PUT /config: 200, config version 2" || e.Before != "7" || e.After != "2" ||
		e.Digest != digestOf([]byte(`{"routes":[]}`)) || e.Diff != "" || e.At.IsZero() {
		t.Errorf("the audit entry: %+v", e)
	}
	if !strings.Contains(f.log.String(), `from the assistant's admin_exec`) {
		t.Errorf("the log: %s", f.log.String())
	}
	// The entry's place is given back: the next write goes, and is recorded.
	status, header, body, err = a.MemberExec(t.Context(), "ann", "k", "PUT", "/config", "application/json", `"v2"`, []byte(`{"routes":[]}`))
	if err != nil || status != 200 || header.Get("ETag") != `"v3"` {
		t.Fatalf("%d %s %v", status, body, err)
	}
	if got := f.audits(2); len(got) != 2 || got[1].After != "3" || got[1].Outcome != AuditOK {
		t.Errorf("the audit log's writes: %+v", got)
	}

	// The manager's members read-only: the write is refused, naming the
	// member and the reason.
	f.m.mu.Lock()
	f.m.readOnly = "a newer fit wrote them"
	f.m.mu.Unlock()
	if _, _, _, err := a.MemberExec(t.Context(), "ann", "k", "PUT", "/config", "application/json", "", []byte(`{}`)); err == nil ||
		!strings.Contains(err.Error(), "could not be recorded") || !strings.Contains(err.Error(), `the member "k"`) {
		t.Errorf("%v", err)
	}
	f.m.mu.Lock()
	f.m.readOnly = ""
	f.m.mu.Unlock()
	if got := apiAudits(); len(got) != 2 {
		t.Errorf("a refused write is in the audit log: %+v", got)
	}

	// Another version of fit: a write is refused, naming the member; a read
	// still goes.
	f.matchDigest("sha256:99")
	if _, _, _, err := a.MemberExec(t.Context(), "ann", "k", "PUT", "/config", "application/json", "", []byte(`{}`)); err == nil ||
		!strings.Contains(err.Error(), "another version of fit") || !strings.Contains(err.Error(), `the member "k"`) {
		t.Errorf("%v", err)
	}
	if status, _, _, err := a.MemberExec(t.Context(), "vic", "k", "GET", "/config", "", "", nil); err != nil || status != 200 {
		t.Errorf("a read of another version: %d %v", status, err)
	}
	f.matchDigest("sha256:00")

	// A member that has not been read yet is not written.
	f.add(tokenInput("gone", downURL(t)))
	if _, _, _, err := a.MemberExec(t.Context(), "ann", "gone", "PUT", "/config", "application/json", "", []byte(`{}`)); err == nil ||
		!strings.Contains(err.Error(), "has not been read yet") || !strings.Contains(err.Error(), `the member "gone"`) {
		t.Errorf("%v", err)
	}
	// A member there is none of.
	if _, _, _, err := a.MemberExec(t.Context(), "ann", "nope", "GET", "/status", "", "", nil); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("%v", err)
	}
	// A method the Admin API does not take, or that admin_exec never sends
	// (its methods are GET, POST, PUT, PATCH and DELETE).
	for _, method := range []string{"TRACE", "HEAD"} {
		if _, _, _, err := a.MemberExec(t.Context(), "ann", "k", method, "/status", "", "", nil); err == nil || !strings.Contains(err.Error(), method) {
			t.Errorf("%s: %v", method, err)
		}
	}
	if got := apiAudits(); len(got) != 2 {
		t.Errorf("a refused write is in the audit log: %+v", got)
	}
}

// TestAssistantMemberExecBounds: a member's write is bounded: a request too
// large is refused, a slow member is not waited for past the caller's
// context, and a member that cannot be reached says so, naming it.
func TestAssistantMemberExecBounds(t *testing.T) {
	f := newFixture(t, config.Cluster{MaxNodes: 8, MaxConcurrency: 4, MaxResponseBytes: 4096})
	f.matchDigest("sha256:00")
	slow := newFakeMember(t, false)
	slow.set(func(m *fakeMember) { m.delay = 500 * time.Millisecond })
	f.add(tokenInput("slow", slow.srv.URL))
	f.waitState("slow", "to be read", func(s State) bool { return s.Node != nil })
	a := f.m.Assistant()

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, _, _, err := a.MemberExec(ctx, "tester", "slow", "PUT", "/config", "application/json", "", []byte(`{}`)); err == nil ||
		!strings.Contains(err.Error(), "did not answer in time") || !strings.Contains(err.Error(), `the member "slow"`) {
		t.Errorf("%v", err)
	}
	big := make([]byte, f.m.lim.maxBytes+1)
	if _, _, _, err := a.MemberExec(t.Context(), "tester", "slow", "PUT", "/config", "application/json", "", big); err == nil ||
		!strings.Contains(err.Error(), "at most") || !strings.Contains(err.Error(), `the member "slow"`) {
		t.Errorf("%v", err)
	}
	gone := newFakeMember(t, false)
	f.add(tokenInput("down", gone.srv.URL))
	f.waitUp("down")
	gone.srv.Close()
	if _, _, _, err := a.MemberExec(t.Context(), "tester", "down", "GET", "/status", "", "", nil); err == nil || !strings.Contains(err.Error(), `"down"`) {
		t.Errorf("%v", err)
	}
}

// TestAssistantMemberExecAuditUnknown: a write the member does not answer is
// recorded as unknown, with the body's digest and no After, and the place its
// audit entry held is given back for the next write.
func TestAssistantMemberExecAuditUnknown(t *testing.T) {
	f := newFixture(t, config.Cluster{MaxNodes: 8, MaxConcurrency: 4, Timeout: config.Duration(300 * time.Millisecond)})
	f.matchDigest("sha256:00")
	mem := newFakeMember(t, false)
	f.add(tokenInput("k", mem.srv.URL))
	f.waitUp("k")
	a := f.m.Assistant()
	body := []byte(`{"reason":"test"}`)
	// The member keeps the state its last poll read, and stops answering
	// before the call timeout.
	mem.set(func(m *fakeMember) { m.delay = time.Second })
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, _, _, err := a.MemberExec(ctx, "ann", "k", "POST", "/reload", "application/json", "", body); err == nil ||
		!strings.Contains(err.Error(), `the member "k"`) {
		t.Fatalf("%v", err)
	}
	got := f.audits(1)
	if len(got) != 1 {
		t.Fatalf("the audit log's writes: %+v", got)
	}
	if e := got[0]; e.User != "ann" || e.Node != "k" || e.Action != ActionAPI || e.Outcome != AuditUnknown ||
		e.After != "" || !strings.Contains(e.Detail, "admin_exec: POST /reload: not answered") ||
		e.Digest != digestOf(body) || e.Diff != "" {
		t.Errorf("the audit entry: %+v", e)
	}
	// The place the entry held is given back: another write goes.
	mem.set(func(m *fakeMember) { m.delay = 0 })
	if status, _, _, err := a.MemberExec(t.Context(), "ann", "k", "POST", "/reload", "application/json", "", body); err != nil || status != 200 {
		t.Fatalf("%d %v", status, err)
	}
	if got := f.audits(2); len(got) != 2 || got[1].Outcome != AuditOK {
		t.Errorf("the audit log's writes: %+v", got)
	}
	// A full audit backlog refuses the write before it is sent, and gives
	// the place back when the backlog drains. The writer gives back the
	// places its entries held after it writes them, so wait for it: setting
	// held while a decrement is still due would make the next write go.
	f.waitHeld(t)
	f.m.pass.mu.Lock()
	f.m.pass.held = MaxPassAudit
	f.m.pass.mu.Unlock()
	if _, _, _, err := a.MemberExec(t.Context(), "ann", "k", "POST", "/reload", "application/json", "", body); err == nil ||
		!strings.Contains(err.Error(), "still being recorded") {
		t.Errorf("%v", err)
	}
	f.m.pass.mu.Lock()
	f.m.pass.held = 0
	f.m.pass.mu.Unlock()
	if status, _, _, err := a.MemberExec(t.Context(), "ann", "k", "POST", "/reload", "application/json", "", body); err != nil || status != 200 {
		t.Fatalf("%d %v", status, err)
	}
}

// waitHeld waits for the audit writer to give back the places its entries held,
// so that a test that fills the backlog cannot race the writer's decrement.
func (f *fixture) waitHeld(t *testing.T) {
	t.Helper()
	waitFor(t, "the audit places to be given back", func() bool {
		f.m.pass.mu.Lock()
		defer f.m.pass.mu.Unlock()
		return f.m.pass.held == 0
	})
}
