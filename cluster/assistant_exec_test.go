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

	// A viewer reads the member.
	status, header, body, err := a.MemberExec(t.Context(), "vic", "k", "GET", "/config", "", "", nil)
	if err != nil || status != 200 || string(body) != passConfig || header.Get("ETag") != `"v1"` {
		t.Fatalf("%d %s %v", status, body, err)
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
	// An admin's write goes, with the body, the type and If-Match.
	status, header, body, err = a.MemberExec(t.Context(), "ann", "k", "PUT", "/config", "application/json", `"v1"`, []byte(`{"routes":[]}`))
	if err != nil || status != 200 || !strings.Contains(string(body), `"version":2`) || header.Get("ETag") != `"v2"` {
		t.Fatalf("%d %s %v", status, body, err)
	}
	r, b := pt.last()
	if r.Method != "PUT" || r.URL.Path != "/config" || b != `{"routes":[]}` || r.Header.Get("If-Match") != `"v1"` || r.Header.Get("Content-Type") != "application/json" {
		t.Errorf("%v %q", r, b)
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
	// A method the Admin API does not take.
	if _, _, _, err := a.MemberExec(t.Context(), "ann", "k", "TRACE", "/status", "", "", nil); err == nil || !strings.Contains(err.Error(), "TRACE") {
		t.Errorf("%v", err)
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
