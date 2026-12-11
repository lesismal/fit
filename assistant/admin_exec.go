package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/lesismal/fit/config"
)

// admin_exec is the write tool that calls the Admin API in process, as a
// program with this fit's own token would: one request, with its method,
// path, query and body. It goes through the write tools' one confirmation
// path (write.go): a change it makes waits for the person to confirm it in
// the panel, unless their confirmations are off, and is made exactly once;
// a GET changes nothing, and runs at once so that the model can read a state
// after a change.
//
// Some paths are never called, whatever the method: the ones that issue or
// revoke a token shown once, change the Admin API's own listener or tunnel,
// import or export a whole config, and change a manager's record of a node.
// The console's own API is not the Admin API's, and is never reached.

// ToolAdminExec is the Admin API's write tool.
const ToolAdminExec = "admin_exec"

// The formats of a request's body.
const (
	bodyJSON = "json"
	bodyText = "text"
)

// adminExecMethods are the methods admin_exec calls.
var adminExecMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}

// adminExecRefused are the Admin API's paths admin_exec never calls, whatever
// its method, and why.
var adminExecRefused = []struct{ path, why string }{
	{"/tokens", "it issues or revokes a role's link tokens, and a token is shown once, to the person who asks for it"},
	{"/api-tokens", "it issues or revokes the Admin API's own tokens, and a token is shown once, to the person who asks for it"},
	{"/admin-api", "it changes the Admin API's own listener or its tunnel, which can lock the person out of the API"},
	{"/config/import", "it imports a whole config over the running one"},
	{"/config/export", "it exports a whole config, its secrets with it"},
	{"/node/managed", "it changes a manager's record of what it owns in a node's config"},
}

// adminExecArgs are admin_exec's arguments: the request, and the summary the
// panel shows the person.
type adminExecArgs struct {
	Summary    string `json:"summary"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	Query      string `json:"query,omitempty"`
	Body       string `json:"body,omitempty"`
	BodyFormat string `json:"body_format,omitempty"`
	IfMatch    string `json:"if_match,omitempty"`
	// Member, when not "", is the member of this manager's the request runs
	// on, through the manager: admin_exec takes it only there.
	Member string `json:"member,omitempty"`
}

// adminExecTool returns admin_exec.
func adminExecTool() *Tool {
	return &Tool{Name: ToolAdminExec, Group: GroupAdmin, Level: config.AssistantWrite, Kind: KindWrite,
		Description: "Call this fit's Admin API in process, as a program with its token would: one request, with its method (GET, POST, PUT, PATCH or DELETE), path (as /status, /config, /config/text, /reload or /cache/purge), query, and its body as JSON or text, with If-Match when the change names the config's ETag. Its answer comes back: the status the API answered, the body redacted and cut to the result's bound, and its ETag when it sent one. A change waits for the person to confirm it in the panel, which shows the method, the path, the query and the body, or runs at once when their confirmations are off; a GET changes nothing, and runs at once, to read a state after a change. It is refused, and says why, for the paths that issue or revoke tokens, change the Admin API's own listener or tunnel, import or export a whole config, or change a manager's records, and for the console's own API. Read with the read tools what one of them reads; call admin_exec for what none of them does, and report the status, and the config version or warnings the answer has.",
		Parameters: json.RawMessage(`{"type":"object","properties":{` +
			`"summary":{"type":"string","description":"what this request does, in one short sentence the person reads before it runs"},` +
			`"method":{"type":"string","enum":["GET","POST","PUT","PATCH","DELETE"],"description":"the Admin API's method: a GET reads a state and runs at once; every other method is a change the person confirms"},` +
			`"path":{"type":"string","description":"the Admin API's path, from /, as /status or /config/text; not a URL, and the query is not part of it"},` +
			`"query":{"type":"string","description":"the query string, as dry_run=1, without ?"},` +
			`"body":{"type":"string","description":"the request's body; a GET has none"},` +
			`"body_format":{"type":"string","enum":["json","text"],"description":"how the body is sent: json as application/json (the default), or text as text/plain"},` +
			`"if_match":{"type":"string","description":"the ETag of the config a change is made on, as the read tools give it, when the API takes one"}},` +
			`"required":["summary","method","path"]}`),
		Prepare: prepareAdminExec,
		Execute: executeAdminExec,
	}
}

// adminExecRead reports whether w is a change that changes nothing: a GET,
// which runs at once, for reading a state.
func adminExecRead(w *Write) bool { return w.Tool == ToolAdminExec && w.Method == "GET" }

// prepareAdminExec checks a request and makes the write it would make,
// changing nothing.
func prepareAdminExec(c *Call) (*Write, error) {
	var args adminExecArgs
	if err := c.Decode(&args); err != nil {
		return nil, err
	}
	w, err := adminExecWrite(&args)
	if err != nil {
		return nil, err
	}
	switch {
	case w.Member != "":
		// The request runs on the member, through the manager: this fit's
		// own Admin API is not needed.
		if c.a == nil || c.a.o.Cluster == nil {
			return nil, fmt.Errorf("this fit manages no other fits (admin.cluster), so the member %q is not one admin_exec can run a request on", w.Member)
		}
	case c.a != nil && c.a.o.API == nil:
		return nil, errNoAPI
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	w.Args = raw
	return w, nil
}

// adminExecWrite checks a request and returns the pending write it makes: the
// method, the path cleaned, the query and the body, the summary the card
// shows, and the ETag a change is made on. It changes nothing.
func adminExecWrite(args *adminExecArgs) (*Write, error) {
	summary := strings.TrimSpace(args.Summary)
	switch {
	case summary == "":
		return nil, errors.New("summary says what the request does, in a few words, for the person who confirms it")
	case len(summary) > maxSummaryBytes:
		return nil, fmt.Errorf("summary is at most %d bytes", maxSummaryBytes)
	}
	method := strings.ToUpper(strings.TrimSpace(args.Method))
	if !slices.Contains(adminExecMethods, method) {
		return nil, fmt.Errorf("method is one of %s, not %q", strings.Join(adminExecMethods, ", "), args.Method)
	}
	p, why := adminExecPath(args.Path)
	if why != "" {
		return nil, errors.New(why)
	}
	q, why := adminExecQuery(args.Query)
	if why != "" {
		return nil, errors.New(why)
	}
	format := strings.ToLower(strings.TrimSpace(args.BodyFormat))
	switch format {
	case "":
		if args.Body != "" {
			format = bodyJSON
		}
	case bodyJSON, bodyText:
	default:
		return nil, errors.New(`body_format is "json" or "text", not ` + strconv.Quote(args.BodyFormat))
	}
	if method == "GET" && args.Body != "" {
		return nil, errors.New("a GET has no body: read a state with its path and query")
	}
	if why := adminExecIfMatch(args.IfMatch); why != "" {
		return nil, errors.New(why)
	}
	member := strings.TrimSpace(args.Member)
	if hasControl(member) {
		return nil, errors.New("member holds a control character")
	}
	return &Write{Tool: ToolAdminExec, Summary: summary, Method: method, Path: p, Query: q,
		Body: args.Body, BodyFormat: format, IfMatch: args.IfMatch, Member: member, Valid: true, Status: WritePending}, nil
}

// adminExecPath returns the path a request runs, cleaned and escaped, or why
// it is refused: not a path at all, one admin_exec never calls, or one of the
// console's own API rather than the Admin API's.
func adminExecPath(p string) (string, string) {
	switch {
	case !strings.HasPrefix(p, "/"):
		return "", "the path must start with /, as /status or /config/text: it is the Admin API's path, not a URL"
	case strings.HasPrefix(p, "//"):
		return "", "the path must be a path, not //host"
	case strings.ContainsAny(p, "?#"):
		return "", "the path holds ? or #: the query is its own argument, as query"
	case hasControl(p):
		return "", "the path holds a control character"
	}
	// It is checked as the Admin API decodes it: %2f, %74 and %2e%2e reach
	// the same handlers as /, t and .., and must not slip past a refusal.
	u, err := url.Parse(p)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" {
		return "", "the path is not a plain path of the Admin API: " + strconv.Quote(p)
	}
	if hasControl(u.Path) {
		return "", "the path holds a control character"
	}
	clean := path.Clean(u.Path)
	for _, r := range adminExecRefused {
		if underPath(clean, r.path) {
			return "", fmt.Sprintf("%s is refused: %s", r.path, r.why)
		}
	}
	if underPath(clean, "/api") {
		return "", "the console's own API is not the Admin API's, and admin_exec never reaches it: call the Admin API's paths, as /status, /config or /reload"
	}
	return (&url.URL{Path: clean}).EscapedPath(), ""
}

// underPath reports whether p is prefix itself, or a path under it.
func underPath(p, prefix string) bool { return p == prefix || strings.HasPrefix(p, prefix+"/") }

// hasControl reports whether s holds a control character.
func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// adminExecQuery returns the query a request sends, without its ?, or why it
// is refused.
func adminExecQuery(q string) (string, string) {
	q = strings.TrimPrefix(strings.TrimSpace(q), "?")
	if q == "" {
		return "", ""
	}
	if hasControl(q) || strings.Contains(q, "#") {
		return "", "the query holds a control character or #"
	}
	vals, err := url.ParseQuery(q)
	if err != nil {
		return "", "the query does not parse: " + err.Error()
	}
	for k, vs := range vals {
		if hasControl(k) || slices.ContainsFunc(vs, hasControl) {
			return "", "the query holds a control character"
		}
	}
	return q, ""
}

// adminExecIfMatch says what is wrong with an If-Match, or "" when it is one.
func adminExecIfMatch(etag string) string {
	if hasControl(etag) {
		return "if_match holds a control character"
	}
	return ""
}

// executeAdminExec calls the Admin API as w says, once it is decided, and
// returns what the model is told: the status the API answered, its body
// redacted and cut to max_tool_result_bytes, and its ETag when it sent one. A
// status that is not a 2xx is the call's error, its answer with it.
func executeAdminExec(c *Call, w *Write) (*Written, error) {
	var args adminExecArgs
	if err := json.Unmarshal(w.Args, &args); err != nil {
		return nil, fmt.Errorf("the write's arguments do not load: %v", err)
	}
	// The request is checked again: a write kept in the store was checked by
	// the rules of the fit that made it, and these must hold whatever it says.
	method := strings.ToUpper(strings.TrimSpace(args.Method))
	if !slices.Contains(adminExecMethods, method) {
		return nil, fmt.Errorf("method is one of %s, not %q", strings.Join(adminExecMethods, ", "), args.Method)
	}
	p, why := adminExecPath(args.Path)
	if why != "" {
		return nil, errors.New(why)
	}
	q, why := adminExecQuery(args.Query)
	if why != "" {
		return nil, errors.New(why)
	}
	format := strings.ToLower(strings.TrimSpace(args.BodyFormat))
	switch format {
	case "", bodyJSON, bodyText:
	default:
		return nil, errors.New(`body_format is "json" or "text"`)
	}
	if method == "GET" && args.Body != "" {
		return nil, errors.New("a GET has no body: read a state with its path and query")
	}
	if why := adminExecIfMatch(args.IfMatch); why != "" {
		return nil, errors.New(why)
	}
	full := p
	if q != "" {
		full += "?" + q
	}
	ctype := ""
	switch format {
	case bodyJSON:
		ctype = "application/json"
	case bodyText:
		ctype = "text/plain"
	}
	var body []byte
	if args.Body != "" {
		body = []byte(args.Body)
	}
	member := strings.TrimSpace(args.Member)
	var ans *apiAnswer
	switch {
	case member != "":
		// The request runs on the member's own Admin API, through the
		// manager: the one write channel the assistant has to a member.
		if c.a.o.Cluster == nil {
			return nil, fmt.Errorf("this fit manages no other fits (admin.cluster), so it cannot run a request on the member %q", member)
		}
		ctx, cancel := context.WithTimeout(c.Context, memberExecWait)
		defer cancel()
		status, header, data, err := c.a.o.Cluster.MemberExec(ctx, c.User, member, method, full, ctype, args.IfMatch, body)
		if err != nil {
			return nil, err
		}
		if header == nil {
			header = http.Header{}
		}
		ans = &apiAnswer{status: status, header: header, body: data}
	default:
		var err error
		ans, err = c.a.api(c.Context, method, full, ctype, args.IfMatch, body)
		if err != nil {
			return nil, err
		}
	}
	limit := int64(config.DefaultAssistantMaxToolResultBytes)
	if c.Settings != nil {
		limit = c.Settings.Limits.ToolResultBytes()
	}
	red := c.a.redactor(c.Settings)
	text, _ := cutText(execResultText(ans.status, execRedacted(red, method, p, ans.body), ans.header.Get("ETag"), member), int(limit))
	if ans.status/100 != 2 {
		return nil, &execError{status: ans.status, result: text,
			msg: fmt.Sprintf("the Admin API answered %d: %s", ans.status, text)}
	}
	return &Written{Status: ans.status, Text: text}, nil
}

// execHide are the members execRedacted leaves out: the config members no
// tool hands a model, at an answer's root and under the config that
// GET /config/effective wraps, so that /config and /config/effective are both
// redacted as config_get redacts them.
var execHide = func() []string {
	hide := slices.Clone(hiddenMembers)
	for _, m := range hiddenMembers {
		hide = append(hide, "config."+m)
	}
	return hide
}()

// execRedacted returns an Admin API answer with its secrets out: a JSON one
// through redactJSON, which leaves out the members no tool hands a model
// (execHide, as config_get does) and replaces every string under a secret's
// name, and any other through the redactor's text. The panel, the audit log
// and the model see this one result.
//
// A GET of /config/<pointer> answers the subtree the pointer names, so its
// hidden members are found from that subtree's own root: the pointer's text
// is never matched against theirs, and a pointer that names a hidden member,
// or a secret, shows none of it.
func execRedacted(red *redactor, method, path string, body []byte) string {
	if method == "GET" {
		if ptr, ok := configPointer(path); ok {
			if hide, whole := execConfigHide(ptr); whole {
				return execHiddenResult
			} else if secretPath(ptr) {
				// The pointer names the secret itself, whose member is not in
				// the answer: a selector is read, anything else is masked.
				var s string
				if json.Unmarshal(body, &s) == nil && selectorValue(ptr[len(ptr)-1], s) {
					return s
				}
				return Redacted
			} else if json.Valid(body) {
				if out, err := red.redactJSON(body, hide); err == nil {
					return string(out)
				}
				return red.text(string(body))
			}
			return red.text(string(body))
		}
	}
	if json.Valid(body) {
		if out, err := red.redactJSON(body, execHide); err == nil {
			return string(out)
		}
	}
	return red.text(string(body))
}

// execHiddenResult is the body a result carries when the config pointer names
// a member no tool hands a model: none of it is shown, as config_get leaves
// it out.
const execHiddenResult = "[hidden: this part of the config is never handed to a model]"

// configPointer returns the JSON pointer tokens a GET /config/<pointer> path
// names, as the Admin API reads them, or nil and false when the path is one
// of the config's own endpoints or not one of its paths at all.
func configPointer(path string) ([]string, bool) {
	if path == "" || path == "/config" || path == "/config/effective" || path == "/config/check" {
		return nil, false
	}
	rest, ok := strings.CutPrefix(path, "/config/")
	if !ok || rest == "" {
		return nil, false
	}
	tokens := strings.Split(rest, "/")
	for i, t := range tokens {
		s, err := url.PathUnescape(t)
		if err != nil || s == "" {
			return nil, false
		}
		tokens[i] = strings.NewReplacer("~1", "/", "~0", "~").Replace(s)
	}
	return tokens, true
}

// execConfigHide returns the members execRedacted leaves out of the answer of
// the config subtree ptr names, relative to that subtree's root, and whether
// the whole subtree is one of the members no tool hands a model.
func execConfigHide(ptr []string) (hide []string, whole bool) {
	at := strings.Join(ptr, ".")
	for _, m := range hiddenMembers {
		switch {
		case at == m || strings.HasPrefix(at, m+"."):
			// The pointer names a hidden member, or a part of one.
			return nil, true
		case strings.HasPrefix(m, at+"."):
			// The pointer names a parent of one.
			hide = append(hide, strings.TrimPrefix(m, at+"."))
		}
	}
	return hide, false
}

// execResultText is what the model is told an Admin API request answered: its
// status, its body as JSON when it is JSON and as text otherwise, its ETag
// when it sent one, and the member it ran on when it ran on one.
func execResultText(status int, body, etag, member string) string {
	out := map[string]any{"status": status, "body": execBody(body)}
	if etag != "" {
		out["etag"] = etag
	}
	if member != "" {
		out["member"] = member
	}
	return jsonText(out)
}

// execBody is a response body as a result carries it: the JSON itself, or the
// text as a string when it is not JSON.
func execBody(text string) any {
	if text != "" && json.Valid([]byte(text)) {
		return json.RawMessage(text)
	}
	return text
}

// execError is an admin_exec call the Admin API answered with a status that
// is not a 2xx: its status, its answer redacted and cut, and the message the
// model is told.
type execError struct {
	status int
	result string
	msg    string
}

func (e *execError) Error() string { return e.msg }

// execFailure returns what a failed exec made, for its audit entry and its
// panel card: the API's status and its answer, or nil for another failure.
func execFailure(err error) *Written {
	var ee *execError
	if errors.As(err, &ee) {
		return &Written{Status: ee.status, Text: ee.result}
	}
	return nil
}
