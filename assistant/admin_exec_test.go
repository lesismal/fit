package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lesismal/fit/assistant/internal/fakeapi"
)

// execAPI is a fake Admin API for admin_exec: every request it takes is kept,
// and it answers with what the test set.
type execAPI struct {
	mu     sync.Mutex
	calls  []execCall
	status int
	ctype  string
	body   string
	etag   string
	// bodies answer a request URI of their own, as GET /config/<pointer>
	// answers the subtree it names.
	bodies map[string]string
}

// execCall is a request execAPI took.
type execCall struct {
	Method, URI, CType, IfMatch, Body string
}

// newExecAPI returns a fake that answers every request with status, body and
// ETag; a status of 0 is 200.
func newExecAPI(status int, ctype, body, etag string) *execAPI {
	return &execAPI{status: status, ctype: ctype, body: body, etag: etag}
}

func (e *execAPI) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		e.calls = append(e.calls, execCall{Method: r.Method, URI: r.URL.RequestURI(), CType: r.Header.Get("Content-Type"),
			IfMatch: r.Header.Get("If-Match"), Body: string(b)})
		status, ctype, body, etag := e.status, e.ctype, e.body, e.etag
		if b, ok := e.bodies[r.URL.RequestURI()]; ok {
			body = b
		}
		e.mu.Unlock()
		if status == 0 {
			status = 200
		}
		if ctype != "" {
			w.Header().Set("Content-Type", ctype)
		}
		if etag != "" {
			w.Header().Set("ETag", etag)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
}

// taken returns the requests the fake took.
func (e *execAPI) taken() []execCall {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]execCall(nil), e.calls...)
}

// execFixture is a chat fixture on execAPI, whose model answers sc's turns.
type execFixture struct {
	*chatFixture
	sc  *script
	api *execAPI
}

// startExec starts an assistant on the fake Admin API, with settings extra,
// whose model answers turns.
func startExec(t *testing.T, extra string, api *execAPI, turns ...fakeapi.Turn) *execFixture {
	t.Helper()
	sc := &script{turns: turns}
	f := startChat(t, extra, sc.next, func(o *Options) { o.API = api.handler() })
	return &execFixture{chatFixture: f, sc: sc, api: api}
}

// execTurn is the model's answer that calls admin_exec with args.
func execTurn(id string, args map[string]any) fakeapi.Turn {
	b, _ := json.Marshal(args)
	return fakeapi.Turn{Calls: []fakeapi.Call{call(id, ToolAdminExec, string(b))}}
}

// execConfirm confirms a write as the fixture's browser, naming no ETag: an
// admin_exec request is no config change.
func execConfirm(t *testing.T, f *chatFixture, conv, id string, rev int) (int, writeAnswer) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"conversation": conv, "revision": rev})
	status, out := f.do("POST", "/api/m/ai/writes/"+id+"/confirm", string(body))
	var res writeAnswer
	if status != 0 && json.Unmarshal([]byte(out), &res) != nil {
		t.Errorf("a confirm's answer is not JSON: %s", out)
	}
	return status, res
}

// execCancel cancels a write as the fixture's browser.
func execCancel(t *testing.T, f *chatFixture, conv, id string, rev int) (int, writeAnswer) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"conversation": conv, "revision": rev})
	status, out := f.do("POST", "/api/m/ai/writes/"+id+"/cancel", string(body))
	var res writeAnswer
	_ = json.Unmarshal([]byte(out), &res)
	return status, res
}

// execAudit reads the audit log as the fixture's browser.
func execAudit(t *testing.T, f *chatFixture, query string) []AuditEntry {
	t.Helper()
	status, body := f.do("GET", "/api/m/ai/audit"+query, "")
	var out struct {
		Entries []AuditEntry `json:"entries"`
	}
	if status != 200 || json.Unmarshal([]byte(body), &out) != nil {
		t.Fatalf("audit: %d %s", status, body)
	}
	return out.Entries
}

// purgeExec is an admin_exec request that changes a cache, with a query and a
// JSON body.
var purgeExec = map[string]any{"summary": "Purge the cache's main zone", "method": "POST", "path": "/cache/purge",
	"query": "zone=main", "body": `{"zone":"main","all":true}`, "body_format": "json"}

// TestAdminExecConfirmRunsOnce: admin_exec's request waits for the person
// with its method, path, query and body on the card; the confirm makes it
// exactly once, answered with the status and the body, and recorded in the
// audit log as an exec; a replay is refused, and the model hears the status
// and the answer on its next turn.
func TestAdminExecConfirmRunsOnce(t *testing.T) {
	api := newExecAPI(200, "application/json", `{"purged":2,"version":2}`, `"etag-2"`)
	f := startExec(t, `"default_level": "write"`, api, execTurn("e1", purgeExec))
	s := f.chat(`{"message": "purge the cache"}`)
	conv, w := confirmEvent(t, s)
	switch {
	case w.ID == "" || w.Tool != ToolAdminExec || w.Summary != "Purge the cache's main zone":
		t.Fatalf("the write: %+v", w)
	case w.Method != "POST" || w.Path != "/cache/purge" || w.Query != "zone=main" || w.BodyFormat != "json":
		t.Errorf("the request on the card: %+v", w)
	case w.Body != `{"zone":"main","all":true}`:
		t.Errorf("the body on the card: %q", w.Body)
	case w.Revision != 1 || w.Status != WritePending || !w.Valid || w.BaseETag != "":
		t.Errorf("the write: %+v", w)
	}
	if calls := api.taken(); len(calls) != 0 {
		t.Errorf("a write that waits for the person was made: %+v", calls)
	}
	// The write is kept with the conversation.
	if c := f.conversation(conv); c.Write == nil || c.Write.ID != w.ID || c.Write.Status != WritePending || c.Write.Method != "POST" {
		t.Fatalf("the conversation's write: %+v", c.Write)
	}

	status, ans := execConfirm(t, f.chatFixture, conv, w.ID, w.Revision)
	if status != 200 || ans.Outcome != OutcomeApplied {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	if ans.Write == nil || ans.Write.Status != WriteApplied || ans.Write.StatusCode != 200 ||
		!bytes.Contains([]byte(ans.Write.Result), []byte(`"purged":2`)) || !bytes.Contains([]byte(ans.Write.Result), []byte(`"status":200`)) {
		t.Errorf("the confirm's write: %+v", ans.Write)
	}
	calls := api.taken()
	if len(calls) != 1 {
		t.Fatalf("the Admin API took %d requests: %+v", len(calls), calls)
	}
	c := calls[0]
	if c.Method != "POST" || c.URI != "/cache/purge?zone=main" || c.CType != "application/json" || c.Body != `{"zone":"main","all":true}` || c.IfMatch != "" {
		t.Errorf("the request the Admin API took: %+v", c)
	}
	// A replay is refused, and makes nothing.
	if status, ans := execConfirm(t, f.chatFixture, conv, w.ID, w.Revision); status != 409 || ans.Outcome != OutcomeRefused {
		t.Errorf("a replay: %d %+v", status, ans)
	}
	if len(api.taken()) != 1 {
		t.Errorf("a replay made the request again: %+v", api.taken())
	}
	// The audit log has it as an exec: its user, conversation, method, path
	// and the status and result.
	entries := execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 1 {
		t.Fatalf("the audit log's execs: %+v", entries)
	}
	e := entries[0]
	if e.User != "ada" || e.Conversation != conv || e.Kind != AuditExec || e.Tool != ToolAdminExec ||
		e.Method != "POST" || e.Path != "/cache/purge" || e.Query != "zone=main" || e.Status != 200 || e.Outcome != OutcomeApplied {
		t.Errorf("the audit entry: %+v", e)
	}
	if !bytes.Contains([]byte(e.Result), []byte(`"purged":2`)) {
		t.Errorf("the audit entry's result: %q", e.Result)
	}
	if writes := execAudit(t, f.chatFixture, "?kind=write"); len(writes) != 0 {
		t.Errorf("an exec is logged as a write: %+v", writes)
	}
	// The model hears the status and the answer on its next turn.
	f.sc.turns, f.sc.n = []fakeapi.Turn{{Text: "Done."}}, 0
	if s := f.chat(`{"conversation": "` + conv + `", "message": "and now?"}`); s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	reqs := f.model.Requests()
	if sys := fakeapi.System(reqs[len(reqs)-1]); !bytes.Contains([]byte(sys), []byte("the Admin API answered 200")) ||
		!bytes.Contains([]byte(sys), []byte(`"purged":2`)) {
		t.Errorf("the model was not told the request's status and answer: %s", sys)
	}
}

// TestAdminExecCancelChangesNothing: a cancel drops the request and sends
// nothing; a confirm after it is refused.
func TestAdminExecCancelChangesNothing(t *testing.T) {
	api := newExecAPI(200, "application/json", `{"ok":true}`, "")
	f := startExec(t, `"default_level": "write"`, api, execTurn("e1", purgeExec))
	s := f.chat(`{"message": "purge the cache"}`)
	conv, w := confirmEvent(t, s)
	status, ans := execCancel(t, f.chatFixture, conv, w.ID, w.Revision)
	if status != 200 || ans.Outcome != OutcomeCancelled {
		t.Fatalf("the cancel: %d %+v", status, ans)
	}
	if ans.Write == nil || ans.Write.Status != WriteCancelled || ans.Write.StatusCode != 0 {
		t.Errorf("the cancel's write: %+v", ans.Write)
	}
	if calls := api.taken(); len(calls) != 0 {
		t.Errorf("a cancelled request was sent: %+v", calls)
	}
	if c := f.conversation(conv); c.Write == nil || c.Write.Status != WriteCancelled {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
	if status, ans := execConfirm(t, f.chatFixture, conv, w.ID, w.Revision); status != 409 || ans.Outcome != OutcomeRefused {
		t.Errorf("a confirm after the cancel: %d %+v", status, ans)
	}
	if len(api.taken()) != 0 {
		t.Errorf("a confirm after the cancel sent the request: %+v", api.taken())
	}
	entries := execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 1 || entries[0].Outcome != OutcomeCancelled || entries[0].Method != "POST" || entries[0].Path != "/cache/purge" {
		t.Errorf("the audit log's execs: %+v", entries)
	}
}

// TestAdminExecConcurrentConfirm: two confirms of one request send it once:
// one answers 200, the other 409.
func TestAdminExecConcurrentConfirm(t *testing.T) {
	api := newExecAPI(200, "application/json", `{"ok":true}`, "")
	f := startExec(t, `"default_level": "write"`, api, execTurn("e1", purgeExec))
	s := f.chat(`{"message": "purge the cache"}`)
	conv, w := confirmEvent(t, s)
	body, _ := json.Marshal(map[string]any{"conversation": conv, "revision": w.Revision})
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
	if calls := api.taken(); len(calls) != 1 {
		t.Errorf("the request was sent %d times: %+v", len(calls), calls)
	}
	entries := execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 1 || entries[0].Outcome != OutcomeApplied || entries[0].Status != 200 {
		t.Errorf("the audit log's execs: %+v", entries)
	}
}

// TestAdminExecConfirmWritesIgnored: a settings document that still says
// confirm_writes false no longer makes a request at once: it waits for the
// person, is sent only on the confirm, and the audit log has it.
func TestAdminExecConfirmWritesIgnored(t *testing.T) {
	api := newExecAPI(200, "application/json", `{"version":2}`, "")
	f := startExec(t, `"users": [{"username": "ada", "level": "write", "confirm_writes": false}]`, api,
		execTurn("e1", purgeExec), fakeapi.Turn{Text: "Purged."})
	s := f.chat(`{"message": "purge the cache"}`)
	conv, w := confirmEvent(t, s)
	if len(api.taken()) != 0 {
		t.Fatalf("a request that waits for the person was sent: %+v", api.taken())
	}
	status, ans := execConfirm(t, f.chatFixture, conv, w.ID, w.Revision)
	if status != 200 || ans.Outcome != OutcomeApplied || ans.Write == nil || ans.Write.Status != WriteApplied {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	if ans.Write == nil || !bytes.Contains([]byte(ans.Write.Result), []byte(`"version":2`)) {
		t.Fatalf("the confirm's result: %+v", ans.Write)
	}
	if calls := api.taken(); len(calls) != 1 || calls[0].Method != "POST" || calls[0].Body != `{"zone":"main","all":true}` {
		t.Fatalf("the requests the Admin API took: %+v", calls)
	}
	c := f.conversation(conv)
	if c.Write == nil || c.Write.Status != WriteApplied {
		t.Errorf("the conversation's write: %+v", c.Write)
	}
	entries := execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 1 || entries[0].Outcome != OutcomeApplied || entries[0].Status != 200 || entries[0].Method != "POST" {
		t.Errorf("the audit log's execs: %+v", entries)
	}
}

// TestAdminExecGETRunsAtOnce: a GET changes nothing, and runs without a
// confirm event, so the model reads a state after a change; the audit log
// still has it.
func TestAdminExecGETRunsAtOnce(t *testing.T) {
	api := newExecAPI(200, "application/json", `{"state":"running"}`, "")
	f := startExec(t, `"default_level": "write"`, api,
		execTurn("e1", map[string]any{"summary": "Read the status", "method": "GET", "path": "/status"}),
		fakeapi.Turn{Text: "It is running."})
	s := f.chat(`{"message": "is it running?"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	if len(s.of(EventConfirm)) != 0 {
		t.Error("a GET asked for a confirmation")
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || res[0].Error || !bytes.Contains([]byte(res[0].Content), []byte(`"state":"running"`)) ||
		!bytes.Contains([]byte(res[0].Content), []byte(`"status":200`)) {
		t.Fatalf("the call's result: %+v", res)
	}
	calls := api.taken()
	if len(calls) != 1 || calls[0].Method != "GET" || calls[0].URI != "/status" || calls[0].Body != "" || calls[0].CType != "" {
		t.Fatalf("the requests the Admin API took: %+v", calls)
	}
	entries := execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 1 || entries[0].Method != "GET" || entries[0].Path != "/status" || entries[0].Status != 200 {
		t.Errorf("the audit log's execs: %+v", entries)
	}
}

// TestAdminExecRefusedPaths: the paths that issue or revoke a token, change
// the Admin API's own listener or tunnel, import or export a whole config, or
// change a manager's records are refused whatever the method, and so is the
// console's own API; nothing is sent.
func TestAdminExecRefusedPaths(t *testing.T) {
	cases := []struct{ path, why string }{
		{"/tokens", "refused"},
		{"/tokens/llm", "refused"},
		{"/api-tokens", "refused"},
		{"/api-tokens/0123", "refused"},
		{"/admin-api", "refused"},
		{"/admin-api/tunnel", "refused"},
		{"/config/import", "refused"},
		{"/config/export", "refused"},
		{"/node/managed", "refused"},
		{"/%74okens/llm", "refused"},
		{"/tokens%2Fllm", "refused"},
		{"/api-tokens%2f0123", "refused"},
		{"/config/%2e%2e/node/managed", "refused"},
		{"/%2Fapi-tokens", "refused"},
		{"/api%2Fm%2Fai%2Fchat", "console's own API"},
		{"/api/m/ai/chat", "console's own API"},
		{"/api/session", "console's own API"},
		{"status", "must start with /"},
		{"//evil.example/x", "not //host"},
		{"/status?x=1", "query is its own argument"},
		{"/status%zz", "not a plain path"},
		{"/status%00", "control character"},
	}
	for _, c := range cases {
		for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
			args := map[string]any{"summary": "Try a path", "method": method, "path": c.path}
			b, _ := json.Marshal(args)
			if _, err := prepareAdminExec(&Call{Args: b}); err == nil || !strings.Contains(err.Error(), c.why) {
				t.Errorf("%s %s: %v, want a refusal saying %q", method, c.path, err, c.why)
			}
		}
	}
	// The request is checked again once it is decided: a write kept in the
	// store, checked by other rules, sends nothing.
	api := newExecAPI(200, "application/json", `{}`, "")
	f := startExec(t, `"default_level": "write"`, api)
	c := &Call{Context: context.Background(), a: f.a, Settings: f.a.Settings()}
	for _, path := range []string{"/tokens/llm", "/admin-api/tunnel", "/api/m/ai/chat", "/%74okens/llm", "/config/%2e%2e/node/managed"} {
		args, _ := json.Marshal(map[string]any{"summary": "A kept request", "method": "POST", "path": path})
		w := &Write{Tool: ToolAdminExec, Args: args}
		if _, err := executeAdminExec(c, w); err == nil {
			t.Errorf("the kept request to %s was made", path)
		}
	}
	if calls := api.taken(); len(calls) != 0 {
		t.Errorf("a refused path was sent: %+v", calls)
	}
}

// TestAdminExecInvalidArgs: a call that is not a request is refused with its
// reason, and nothing waits for the person.
func TestAdminExecInvalidArgs(t *testing.T) {
	base := func() map[string]any {
		return map[string]any{"summary": "A request", "method": "POST", "path": "/cache/purge"}
	}
	cases := map[string]struct {
		edit map[string]any
		why  string
	}{
		"summary":      {map[string]any{"summary": "  "}, "summary says what the request does"},
		"method":       {map[string]any{"method": "HEAD"}, "method is one of"},
		"body format":  {map[string]any{"body_format": "yaml", "body": "{}"}, `body_format is "json" or "text"`},
		"GET body":     {map[string]any{"method": "GET", "body": "{}"}, "a GET has no body"},
		"query":        {map[string]any{"query": "a=%zz"}, "the query does not parse"},
		"if_match":     {map[string]any{"if_match": "a\x01b"}, "if_match holds a control character"},
		"summary long": {map[string]any{"summary": strings.Repeat("x", maxSummaryBytes+1)}, "summary is at most"},
	}
	for name, c := range cases {
		args := base()
		for k, v := range c.edit {
			args[k] = v
		}
		b, _ := json.Marshal(args)
		if _, err := prepareAdminExec(&Call{Args: b}); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v, want a refusal saying %q", name, err, c.why)
		}
	}
}

// TestAdminExecCutAndRedacts: an answer is cut to max_tool_result_bytes and
// redacted, on its way to the model and into the write the panel keeps.
func TestAdminExecCutAndRedacts(t *testing.T) {
	const secret = "Bearer abcdefghijklmnop1234"
	body := `{"log":"` + secret + `","padding":"` + strings.Repeat("x", 4000) + `"}`
	t.Run("direct", func(t *testing.T) {
		api := newExecAPI(200, "application/json", body, "")
		f := startExec(t, `"default_level": "write", "limits": {"max_tool_result_bytes": 400}`, api,
			execTurn("e1", map[string]any{"summary": "Read a large state", "method": "GET", "path": "/status"}),
			fakeapi.Turn{Text: "Read."})
		s := f.chat(`{"message": "read it"}`)
		res := s.of(EventToolResult)
		if len(res) != 1 || res[0].Error {
			t.Fatalf("the call's result: %+v", res)
		}
		if len(res[0].Content) > 600 || !bytes.Contains([]byte(res[0].Content), []byte("[cut:")) {
			t.Errorf("the result is not cut to the bound: %d bytes %q", len(res[0].Content), res[0].Content)
		}
		if bytes.Contains([]byte(res[0].Content), []byte("abcdefghijklmnop1234")) ||
			!bytes.Contains([]byte(res[0].Content), []byte(Redacted)) {
			t.Errorf("the result is not redacted: %q", res[0].Content)
		}
	})
	t.Run("confirmed", func(t *testing.T) {
		api := newExecAPI(200, "application/json", body, "")
		f := startExec(t, `"default_level": "write", "limits": {"max_tool_result_bytes": 400}`, api, execTurn("e1", purgeExec))
		s := f.chat(`{"message": "purge the cache"}`)
		conv, w := confirmEvent(t, s)
		status, ans := execConfirm(t, f.chatFixture, conv, w.ID, w.Revision)
		if status != 200 || ans.Write == nil {
			t.Fatalf("the confirm: %d %+v", status, ans)
		}
		if len(ans.Write.Result) > 600 || !bytes.Contains([]byte(ans.Write.Result), []byte("[cut:")) {
			t.Errorf("the write's result is not cut to the bound: %d bytes", len(ans.Write.Result))
		}
		if bytes.Contains([]byte(ans.Write.Result), []byte("abcdefghijklmnop1234")) ||
			!bytes.Contains([]byte(ans.Write.Result), []byte(Redacted)) {
			t.Errorf("the write's result is not redacted: %q", ans.Write.Result)
		}
	})
}

// TestAdminExecAPIErrorIsAudited: a request the Admin API refuses fails with
// its status and answer, and the audit log keeps it.
func TestAdminExecAPIErrorIsAudited(t *testing.T) {
	api := newExecAPI(422, "application/json", `{"error":"the config does not check"}`, "")
	f := startExec(t, `"users": [{"username": "ada", "level": "write", "confirm_writes": false}]`, api,
		execTurn("e1", map[string]any{"summary": "Save the config text", "method": "PUT", "path": "/config/text",
			"query": "format=conf&members=admin", "body": "admin { address = 127.0.0.1:2019 }", "body_format": "text",
			"if_match": `"etag-1"`}),
		fakeapi.Turn{Text: "It was refused."})
	s := f.chat(`{"message": "save it"}`)
	conv, w := confirmEvent(t, s)
	if len(api.taken()) != 0 {
		t.Fatalf("a request that waits for the person was sent: %+v", api.taken())
	}
	status, ans := execConfirm(t, f.chatFixture, conv, w.ID, w.Revision)
	if status != 422 || ans.Outcome != OutcomeFailed || ans.Write == nil || ans.Write.Status != WriteFailed ||
		!bytes.Contains([]byte(ans.Write.Error), []byte("the Admin API answered 422")) ||
		!bytes.Contains([]byte(ans.Write.Error), []byte("the config does not check")) {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	calls := api.taken()
	if len(calls) != 1 || calls[0].Method != "PUT" || calls[0].URI != "/config/text?format=conf&members=admin" ||
		calls[0].CType != "text/plain" || calls[0].IfMatch != `"etag-1"` {
		t.Fatalf("the request the Admin API took: %+v", calls)
	}
	entries := execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 1 || entries[0].Outcome != OutcomeFailed || entries[0].Status != 422 ||
		!bytes.Contains([]byte(entries[0].Result), []byte("the config does not check")) {
		t.Errorf("the audit log's execs: %+v", entries)
	}
}

// TestAdminExecConfirmAPIError: a confirmed request the API refuses fails the
// write with the status and answer, and the audit log keeps it.
func TestAdminExecConfirmAPIError(t *testing.T) {
	api := newExecAPI(500, "application/json", `{"error":"the change failed"}`, "")
	f := startExec(t, `"default_level": "write"`, api, execTurn("e1", purgeExec))
	s := f.chat(`{"message": "purge the cache"}`)
	conv, w := confirmEvent(t, s)
	status, ans := execConfirm(t, f.chatFixture, conv, w.ID, w.Revision)
	if status != 422 || ans.Outcome != OutcomeFailed {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	if ans.Write == nil || ans.Write.Status != WriteFailed || ans.Write.StatusCode != 500 ||
		!bytes.Contains([]byte(ans.Write.Error), []byte("the Admin API answered 500")) {
		t.Errorf("the confirm's write: %+v", ans.Write)
	}
	if calls := api.taken(); len(calls) != 1 {
		t.Errorf("the request was sent %d times", len(calls))
	}
	entries := execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 1 || entries[0].Outcome != OutcomeFailed || entries[0].Status != 500 {
		t.Errorf("the audit log's execs: %+v", entries)
	}
}

// TestAdminExecBelowLevel: a call of admin_exec by a user whose level is
// below write is not run, is not offered, and says the level it needs.
func TestAdminExecBelowLevel(t *testing.T) {
	api := newExecAPI(200, "application/json", `{}`, "")
	f := startExec(t, `"default_level": "propose"`, api, execTurn("e1", purgeExec), fakeapi.Turn{Text: "I cannot."})
	s := f.chat(`{"message": "purge the cache"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error {
		t.Fatalf("the call's result: %+v", res)
	}
	for _, want := range []string{"ada's level is propose", "needs the level write"} {
		if !bytes.Contains([]byte(res[0].Content), []byte(want)) {
			t.Errorf("the result does not say %q: %s", want, res[0].Content)
		}
	}
	if calls := api.taken(); len(calls) != 0 {
		t.Errorf("a request below the write level was sent: %+v", calls)
	}
	if fakeapi.HasTool(f.model.Requests()[0], ToolAdminExec) {
		t.Error("admin_exec is offered below the write level")
	}
	if entries := execAudit(t, f.chatFixture, "?kind=exec"); len(entries) != 0 {
		t.Errorf("a refused call has an exec audit entry: %+v", entries)
	}
}

// TestAdminExecTool: admin_exec is a write tool of the Admin API's group, and
// the MCP server does not serve it.
func TestAdminExecTool(t *testing.T) {
	tool := adminExecTool()
	if tool.Name != ToolAdminExec || tool.Level != "write" || tool.Kind != KindWrite || tool.Group != GroupAdmin ||
		tool.Prepare == nil || tool.Execute == nil {
		t.Fatalf("the tool: %+v", tool)
	}
	if Served(tool) {
		t.Error("admin_exec is served to outside agents")
	}
	if !isObject(tool.Parameters) {
		t.Error("admin_exec's parameters are not a JSON Schema object")
	}
	if bytes.Contains(tool.Parameters, []byte(`"member"`)) {
		t.Error("admin_exec takes member without managing other fits")
	}
}

// TestAdminExecPathDecoded: an allowed path with an escape is normalized to
// the API's path before it is sent.
func TestAdminExecPathDecoded(t *testing.T) {
	args, _ := json.Marshal(map[string]any{"summary": "Read the status", "method": "GET", "path": "/stat%75s"})
	w, err := prepareAdminExec(&Call{Args: args})
	if err != nil || w.Path != "/status" {
		t.Fatalf("the prepared request: %+v %v", w, err)
	}
	api := newExecAPI(200, "application/json", `{"state":"running"}`, "")
	f := startExec(t, `"default_level": "write"`, api,
		execTurn("e1", map[string]any{"summary": "Read the status", "method": "GET", "path": "/stat%75s"}),
		fakeapi.Turn{Text: "It is running."})
	if s := f.chat(`{"message": "is it running?"}`); s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	calls := api.taken()
	if len(calls) != 1 || calls[0].URI != "/status" {
		t.Fatalf("the requests the Admin API took: %+v", calls)
	}
}

// execConfig is an Admin API answer holding what admin_exec must never hand a
// model or the audit log: console users (a hidden member), the assistant's
// settings, a JWT secret and basic_auth passwords.
var execConfig = `{"admin":{"console":{"users":[{"username":"cfguser","password":"hunter2","password_hash":"` + secretHash + `"}]},` +
	`"assistant":{"providers":[{"name":"p","api_key":"sk-aaaaaaaaaaaaaaaaaaaa"}]},"address":"127.0.0.1:2019"},` +
	`"routes":[{"name":"api","middleware":[{"module":"jwt","params":{"secret":"jwt-hmac-key-1234"}},` +
	`{"module":"basic_auth","params":{"users":[{"username":"bob","password":"letmein"}]}}]}],"tls":{"inline_key":"inline-secret-0123456789"}}`

// execEffective is GET /config/effective's answer: the config under config,
// as the API wraps it.
var execEffective = `{"version":3,"config":` + execConfig + `,"sources":[{"file":"fit.json"}]}`

// execLeaked are the values execConfig holds, and what it hides: none of them
// may be in a result, a card, the audit log or the prompt.
var execLeaked = []string{"hunter2", "letmein", "jwt-hmac-key-1234", "cfguser", secretHash,
	`"admin":{"console":{"users"`, `"admin":{"assistant"`}

// noExecLeaks fails t when where carries a value execConfig holds.
func noExecLeaks(t *testing.T, where, text string) {
	t.Helper()
	for _, s := range execLeaked {
		if strings.Contains(text, s) {
			t.Errorf("%s carries %q: %s", where, s, text)
		}
	}
}

// TestAdminExecRedactsJSON: an answer that is JSON is redacted as config_get
// redacts it: the members hidden from every tool left out, every secret's
// string replaced. The model's result, the confirm card, the audit log and
// the prompt carry the same redacted text, and none of the secrets.
func TestAdminExecRedactsJSON(t *testing.T) {
	t.Run("direct", func(t *testing.T) {
		api := newExecAPI(200, "application/json", execConfig, "")
		f := startExec(t, `"default_level": "write"`, api,
			execTurn("e1", map[string]any{"summary": "Read the config", "method": "GET", "path": "/config"}),
			fakeapi.Turn{Text: "Read."})
		s := f.chat(`{"message": "read the config"}`)
		res := s.of(EventToolResult)
		if len(res) != 1 || res[0].Error {
			t.Fatalf("the call's result: %+v", res)
		}
		noExecLeaks(t, "the model's result", res[0].Content)
		if !strings.Contains(res[0].Content, Redacted) {
			t.Errorf("the model's result is not redacted at all: %s", res[0].Content)
		}
		entries := execAudit(t, f.chatFixture, "?kind=exec")
		if len(entries) != 1 {
			t.Fatalf("the audit log's execs: %+v", entries)
		}
		noExecLeaks(t, "the audit's result", entries[0].Result)
		// The conversation's next turn repeats neither either.
		f.sc.turns, f.sc.n = []fakeapi.Turn{{Text: "Done."}}, 0
		if s := f.chat(`{"conversation": "` + entries[0].Conversation + `", "message": "and now?"}`); s.end == nil {
			t.Fatalf("%+v %s", s.end, s.err)
		}
		reqs := f.model.Requests()
		noExecLeaks(t, "the model's next prompt", fakeapi.System(reqs[len(reqs)-1]))
	})
	t.Run("effective", func(t *testing.T) {
		api := newExecAPI(200, "application/json", execEffective, "")
		f := startExec(t, `"default_level": "write"`, api,
			execTurn("e1", map[string]any{"summary": "Read the effective config", "method": "GET", "path": "/config/effective"}),
			fakeapi.Turn{Text: "Read."})
		s := f.chat(`{"message": "read the effective config"}`)
		res := s.of(EventToolResult)
		if len(res) != 1 || res[0].Error {
			t.Fatalf("the call's result: %+v", res)
		}
		noExecLeaks(t, "the model's result", res[0].Content)
		if !strings.Contains(res[0].Content, Redacted) {
			t.Errorf("the model's result is not redacted at all: %s", res[0].Content)
		}
		entries := execAudit(t, f.chatFixture, "?kind=exec")
		if len(entries) != 1 {
			t.Fatalf("the audit log's execs: %+v", entries)
		}
		noExecLeaks(t, "the audit's result", entries[0].Result)
	})
	t.Run("confirmed", func(t *testing.T) {
		api := newExecAPI(200, "application/json", execConfig, "")
		f := startExec(t, `"default_level": "write"`, api,
			execTurn("e1", map[string]any{"summary": "Check the config", "method": "POST", "path": "/config/check", "query": "dry_run=1"}))
		s := f.chat(`{"message": "check the config"}`)
		conv, w := confirmEvent(t, s)
		status, ans := execConfirm(t, f.chatFixture, conv, w.ID, w.Revision)
		if status != 200 || ans.Write == nil {
			t.Fatalf("the confirm: %d %+v", status, ans)
		}
		noExecLeaks(t, "the confirm card's result", ans.Write.Result)
		if !strings.Contains(ans.Write.Result, Redacted) {
			t.Errorf("the card's result is not redacted at all: %s", ans.Write.Result)
		}
		entries := execAudit(t, f.chatFixture, "?kind=exec")
		if len(entries) != 1 {
			t.Fatalf("the audit log's execs: %+v", entries)
		}
		if entries[0].Query != "dry_run=1" {
			t.Errorf("the audit entry's query: %+v", entries[0])
		}
		noExecLeaks(t, "the audit's result", entries[0].Result)
		// The model's next turn carries the same redacted result, bounded.
		f.sc.turns, f.sc.n = []fakeapi.Turn{{Text: "Done."}}, 0
		if s := f.chat(`{"conversation": "` + conv + `", "message": "and now?"}`); s.end == nil {
			t.Fatalf("%+v %s", s.end, s.err)
		}
		reqs := f.model.Requests()
		noExecLeaks(t, "the model's next prompt", fakeapi.System(reqs[len(reqs)-1]))
	})
}

// TestWriteNoteBoundsExecResult: what a decided exec leaves in the
// conversation's prompt is cut, not the whole 32 KiB result or error.
func TestWriteNoteBoundsExecResult(t *testing.T) {
	long := strings.Repeat("x", 32<<10)
	w := &Write{Tool: ToolAdminExec, Status: WriteApplied, StatusCode: 200, Method: "GET", Path: "/config", Summary: "Read the config", Result: long}
	if note := writeNoteFor(w); len(note) > 2048 || !strings.Contains(note, "…") {
		t.Errorf("the note is %d bytes and not cut: %.200s", len(note), note)
	}
	w.Status, w.Result, w.Error = WriteFailed, "", long
	if note := writeNoteFor(w); len(note) > 2048 || !strings.Contains(note, "…") {
		t.Errorf("the failed note is %d bytes and not cut: %.200s", len(note), note)
	}
}

// execPointerConfig is the running config the pointer tests read: the
// members no tool hands a model, with a console user, the assistant's
// settings, the store, the API's address and token file, and a route with a
// JWT secret and a basic_auth password.
const execPointerConfig = `{"admin":{"console":{"users":[{"username":"cfguser","password":"hunter2","password_hash":"` + secretHash + `"}]},` +
	`"assistant":{"providers":[{"name":"p","api_key_env":"FIT_KEY"}]},"store":{"path":"/var/lib/fit/store.db"},` +
	`"address":"127.0.0.1:2019","token_file":"/etc/fit.token","max_conns":8},` +
	`"llm":{"proxy":{"api":{"address":"127.0.0.1:7000","api_keys":["sk-aaaaaaaaaaaaaaaaaaaa"]}}},` +
	`"routes":[{"name":"api","middleware":[{"module":"jwt","params":{"secret":"jwt-hmac-key-1234"}},` +
	`{"module":"basic_auth","params":{"users":[{"username":"bob","password":"letmein","password_hash":"` + secretHash + `"}]}}]}],` +
	`"tls":{"inline_key":"inline-secret-0123456789"}}`

// execPointerAt returns the JSON the Admin API answers for a config pointer,
// as the value at those tokens.
func execPointerAt(t *testing.T, path string) []byte {
	t.Helper()
	tokens := strings.Split(strings.TrimPrefix(path, "/config/"), "/")
	var v any
	if err := json.Unmarshal([]byte(execPointerConfig), &v); err != nil {
		t.Fatal(err)
	}
	for _, tok := range tokens {
		switch c := v.(type) {
		case map[string]any:
			v = c[tok]
		case []any:
			i, err := strconv.Atoi(tok)
			if err != nil || i < 0 || i >= len(c) {
				t.Fatalf("the pointer %s: %q is no index", path, tok)
			}
			v = c[i]
		default:
			t.Fatalf("the pointer %s: %q is not in the config", path, tok)
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestAdminExecConfigPointerHides: a GET of /config/<pointer> answers a
// subtree, and it is hidden as config_get hides the whole config: the members
// no tool hands a model are left out from the subtree's own root, a pointer
// at one of them, or at a secret, shows none of it, and a pointer elsewhere
// masks the secrets it holds.
func TestAdminExecConfigPointerHides(t *testing.T) {
	red := newRedactor(nil, nil)
	cases := []struct {
		path string
		not  []string
		has  string
	}{
		// A parent of the hidden members: they are left out of its answer.
		{"/config/admin", []string{"cfguser", "hunter2", secretHash, "assistant", "api_key_env", "store.db", "127.0.0.1:2019", "fit.token"}, "max_conns"},
		// A parent of admin.console.users: its members go.
		{"/config/admin/console", []string{"cfguser", "hunter2", secretHash}, ""},
		// The hidden members themselves, and parts of them: none is shown.
		{"/config/admin/store", []string{"store.db"}, execHiddenResult},
		{"/config/admin/assistant", []string{"providers", "api_key_env"}, execHiddenResult},
		{"/config/admin/address", []string{"127.0.0.1:2019"}, execHiddenResult},
		{"/config/admin/token_file", []string{"fit.token"}, execHiddenResult},
		{"/config/admin/console/users", []string{"cfguser", secretHash}, execHiddenResult},
		{"/config/admin/console/users/0", []string{"cfguser", secretHash}, execHiddenResult},
		{"/config/admin/console/users/0/password_hash", []string{secretHash}, execHiddenResult},
		// A secret's own value, outside the hidden members.
		{"/config/routes/0/middleware/0/params/secret", []string{"jwt-hmac-key-1234"}, Redacted},
		{"/config/routes/0/middleware/1/params/users/0/password", []string{"letmein"}, Redacted},
		{"/config/routes/0/middleware/1/params/users/0/password_hash", []string{secretHash}, Redacted},
		{"/config/llm/proxy/api/api_keys", []string{"sk-aaaaaaaaaaaaaaaaaaaa"}, Redacted},
		{"/config/tls/inline_key", []string{"inline-secret-0123456789"}, Redacted},
		// A subtree with a secret in it: its value goes, its shape stays.
		{"/config/routes", []string{"jwt-hmac-key-1234", "letmein"}, "bob"},
		{"/config/routes/0/middleware/0/params", []string{"jwt-hmac-key-1234"}, Redacted},
	}
	for _, c := range cases {
		out := execRedacted(red, "GET", c.path, execPointerAt(t, c.path))
		for _, s := range c.not {
			if strings.Contains(out, s) {
				t.Errorf("%s carries %q: %s", c.path, s, out)
			}
		}
		if c.has != "" && !strings.Contains(out, c.has) {
			t.Errorf("%s does not say %q: %s", c.path, c.has, out)
		}
	}
	// A secret's value that is a selector, as rate_limit's key, is read.
	if out := execRedacted(red, "GET", "/config/routes/0/middleware/0/params/key", []byte(`"ip"`)); out != "ip" {
		t.Errorf("a selector value: %q", out)
	}
	// The whole config, the effective one and a version are redacted as
	// before: at their root and under the effective config's wrapper.
	full := []byte(execPointerConfig)
	if out := execRedacted(red, "GET", "/config", full); strings.Contains(out, "cfguser") || strings.Contains(out, "hunter2") {
		t.Errorf("/config: %s", out)
	}
	effective := []byte(`{"version":3,"config":` + execPointerConfig + `,"sources":[]}`)
	out := execRedacted(red, "GET", "/config/effective", effective)
	if strings.Contains(out, "cfguser") || strings.Contains(out, "hunter2") || !strings.Contains(out, `"version":3`) {
		t.Errorf("/config/effective: %s", out)
	}
	if out := execRedacted(red, "GET", "/versions/3", full); strings.Contains(out, "cfguser") || strings.Contains(out, "hunter2") {
		t.Errorf("/versions/3: %s", out)
	}
	// A POST that answers a config fragment is not a pointer.
	if out := execRedacted(red, "POST", "/config/render", full); strings.Contains(out, "cfguser") {
		t.Errorf("/config/render: %s", out)
	}
}

// TestAdminExecConfigPointerResult: the model and the audit log read a
// pointer's answer redacted: an object with the hidden members left out, and
// a hidden member hidden whole.
func TestAdminExecConfigPointerResult(t *testing.T) {
	api := newExecAPI(200, "application/json", "", "")
	api.bodies = map[string]string{
		"/config/admin/console": string(execPointerAt(t, "/config/admin/console")),
		"/config/admin/store":   string(execPointerAt(t, "/config/admin/store")),
	}
	f := startExec(t, `"default_level": "write"`, api,
		fakeapi.Turn{Calls: []fakeapi.Call{
			call("e1", ToolAdminExec, `{"summary": "Read the console users", "method": "GET", "path": "/config/admin/console"}`),
			call("e2", ToolAdminExec, `{"summary": "Read the store", "method": "GET", "path": "/config/admin/store"}`),
		}},
		fakeapi.Turn{Text: "Read."})
	s := f.chat(`{"message": "read the admin's console and store"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 2 || res[0].Error || res[1].Error {
		t.Fatalf("the calls' results: %+v", res)
	}
	for i, content := range []string{res[0].Content, res[1].Content} {
		for _, secret := range []string{"cfguser", "hunter2", secretHash, "store.db"} {
			if strings.Contains(content, secret) {
				t.Errorf("result %d carries %q: %s", i, secret, content)
			}
		}
	}
	if !strings.Contains(res[0].Content, `"status":200`) || !strings.Contains(res[1].Content, execHiddenResult) {
		t.Errorf("the results: %+v", res)
	}
	entries := execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 2 {
		t.Fatalf("the audit log's execs: %+v", entries)
	}
	for _, e := range entries {
		for _, secret := range []string{"cfguser", "hunter2", secretHash, "store.db"} {
			if strings.Contains(e.Result, secret) {
				t.Errorf("the audit entry carries %q: %+v", secret, e)
			}
		}
	}
}

// TestAdminExecMember: on a manager, admin_exec's member runs the request on
// that member through the manager, after the person confirms it; the card
// names the member, and so do the result and the audit entry. The manager's
// own Admin API is not called.
func TestAdminExecMember(t *testing.T) {
	f, fc := startCluster(t, `"default_level": "write"`, "", execTurn("e1", map[string]any{
		"summary": "Purge the member's cache", "member": "m1", "method": "POST", "path": "/cache/purge",
		"query": "zone=main", "body": `{"zone":"main"}`, "body_format": "json"}))
	s := f.chat(`{"message": "purge m1's cache"}`)
	conv, w := confirmEvent(t, s)
	if w.Member != "m1" || w.Method != "POST" || w.Path != "/cache/purge" || w.Query != "zone=main" {
		t.Fatalf("the write: %+v", w)
	}
	if strings.Contains(fc.called(), "exec ") {
		t.Errorf("a write that waits for the person reached the member: %s", fc.called())
	}
	// The tool lists member on a manager.
	_, body := f.do("GET", "/api/m/ai/tools", "")
	var tl struct {
		Tools []struct {
			Name       string
			Parameters json.RawMessage
		}
	}
	_ = json.Unmarshal([]byte(body), &tl)
	found := false
	for _, x := range tl.Tools {
		if x.Name == ToolAdminExec {
			found = true
			if !bytes.Contains(x.Parameters, []byte(`"member"`)) {
				t.Errorf("admin_exec on a manager takes no member: %s", x.Parameters)
			}
		}
	}
	if !found {
		t.Fatal("admin_exec is not a tool of a manager")
	}

	status, ans := execConfirm(t, f.chatFixture, conv, w.ID, w.Revision)
	if status != 200 || ans.Outcome != OutcomeApplied {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	if ans.Write == nil || ans.Write.Member != "m1" || ans.Write.StatusCode != 200 ||
		!bytes.Contains([]byte(ans.Write.Result), []byte(`"member":"m1"`)) {
		t.Errorf("the confirm's write: %+v", ans.Write)
	}
	if calls := fc.called(); !strings.Contains(calls, "exec ada m1 POST /cache/purge?zone=main application/json") ||
		!strings.Contains(calls, `{"zone":"main"}`) {
		t.Errorf("the member's request: %s", calls)
	}
	if changed := f.cfgs.changed(); len(changed) != 0 {
		t.Errorf("the manager's own Admin API was called: %v", changed)
	}
	entries := execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 1 || entries[0].Member != "m1" || entries[0].Method != "POST" || entries[0].Query != "zone=main" ||
		entries[0].Status != 200 || entries[0].Outcome != OutcomeApplied {
		t.Errorf("the audit entry: %+v", entries)
	}
	// The model's next turn names the member.
	f.sc.turns, f.sc.n = []fakeapi.Turn{{Text: "Done."}}, 0
	if s := f.chat(`{"conversation": "` + conv + `", "message": "and now?"}`); s.end == nil {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	reqs := f.model.Requests()
	if sys := fakeapi.System(reqs[len(reqs)-1]); !bytes.Contains([]byte(sys), []byte("on the member m1")) {
		t.Errorf("the model was not told the member: %s", sys)
	}
}

// TestAdminExecMemberGet: a GET with member changes nothing, runs at once,
// and reads the member's Admin API.
func TestAdminExecMemberGet(t *testing.T) {
	f, fc := startCluster(t, `"default_level": "write"`, "",
		execTurn("e1", map[string]any{"summary": "Read the member's status", "member": "m1", "method": "GET", "path": "/status"}),
		fakeapi.Turn{Text: "It is up."})
	s := f.chat(`{"message": "is m1 up?"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	if len(s.of(EventConfirm)) != 0 {
		t.Error("a GET with member asked for a confirmation")
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || res[0].Error || !bytes.Contains([]byte(res[0].Content), []byte(`"member":"m1"`)) ||
		!bytes.Contains([]byte(res[0].Content), []byte(`"status":200`)) {
		t.Fatalf("the call's result: %+v", res)
	}
	if !strings.Contains(fc.called(), "exec ada m1 GET /status") {
		t.Errorf("the member's request: %s", fc.called())
	}
}

// TestAdminExecMemberErrors: a member that refuses the request, is
// forbidden, or cannot be reached fails the write with its reason and the
// member's name, and the audit log keeps it.
func TestAdminExecMemberErrors(t *testing.T) {
	f, fc := startCluster(t, `"default_level": "write"`, "",
		execTurn("e1", map[string]any{"summary": "Purge the member's cache", "member": "forbidden", "method": "POST", "path": "/cache/purge"}))
	s := f.chat(`{"message": "purge it"}`)
	conv, w := confirmEvent(t, s)
	status, ans := execConfirm(t, f.chatFixture, conv, w.ID, w.Revision)
	if status != 422 || ans.Outcome != OutcomeFailed || !strings.Contains(ans.Error, "may not do this") {
		t.Fatalf("the confirm: %d %+v", status, ans)
	}
	entries := execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 1 || entries[0].Outcome != OutcomeFailed || entries[0].Member != "forbidden" {
		t.Errorf("the audit entry: %+v", entries)
	}
	if !strings.Contains(fc.called(), "exec ada forbidden POST /cache/purge") {
		t.Errorf("the member's request: %s", fc.called())
	}

	// A member that cannot be reached: the call is an error, and the audit
	// log has it as a failed exec of that member.
	fc.mu.Lock()
	fc.calls = nil
	fc.mu.Unlock()
	f.sc.turns, f.sc.n = []fakeapi.Turn{execTurn("e2", map[string]any{"summary": "Read the member's status", "member": "down", "method": "GET", "path": "/status"}),
		fakeapi.Turn{Text: "It is down."}}, 0
	s = f.chat(`{"message": "is it up?"}`)
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !bytes.Contains([]byte(res[0].Content), []byte(`the member "down"`)) {
		t.Fatalf("the call's result: %+v", res)
	}
	entries = execAudit(t, f.chatFixture, "?kind=exec")
	if len(entries) != 2 || entries[0].Member != "down" || entries[0].Outcome != OutcomeFailed {
		t.Errorf("the audit entries: %+v", entries)
	}
}

// TestAdminExecMemberOnlyOnManager: a fit that manages no other fits refuses
// a member, and its tool does not list one.
func TestAdminExecMemberOnlyOnManager(t *testing.T) {
	api := newExecAPI(200, "application/json", `{}`, "")
	f := startExec(t, `"default_level": "write"`, api,
		execTurn("e1", map[string]any{"summary": "Purge the member's cache", "member": "m1", "method": "POST", "path": "/cache/purge"}),
		fakeapi.Turn{Text: "I cannot."})
	s := f.chat(`{"message": "purge m1's cache"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	if len(s.of(EventConfirm)) != 0 {
		t.Error("a member on a fit that manages none asked for a confirmation")
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !bytes.Contains([]byte(res[0].Content), []byte("manages no other fits")) {
		t.Fatalf("the call's result: %+v", res)
	}
	if calls := api.taken(); len(calls) != 0 {
		t.Errorf("a member's request reached the local Admin API: %+v", calls)
	}
}

// TestAdminExecMemberTimeout: the assistant waits for a member no longer than
// memberExecWait, then the call fails.
func TestAdminExecMemberTimeout(t *testing.T) {
	old := memberExecWait
	memberExecWait = 50 * time.Millisecond
	t.Cleanup(func() { memberExecWait = old })
	f, fc := startCluster(t, `"default_level": "write"`, "",
		execTurn("e1", map[string]any{"summary": "Read the member's status", "member": "slow", "method": "GET", "path": "/status"}),
		fakeapi.Turn{Text: "It did not answer."})
	s := f.chat(`{"message": "is it up?"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !bytes.Contains([]byte(res[0].Content), []byte("context deadline exceeded")) {
		t.Fatalf("the call's result: %+v", res)
	}
	if !strings.Contains(fc.called(), "exec ada slow GET /status") {
		t.Errorf("the member's request: %s", fc.called())
	}
}
