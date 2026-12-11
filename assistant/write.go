package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lesismal/fit/app/console"
	"github.com/lesismal/fit/config"
)

// The write tools. A write tool changes fit: its call prepares the change
// (checks it and diffs it against the running config) and changes nothing.
// The chat then either makes it at once, when the user's confirm_writes is
// off, or keeps it with the conversation and ends the turn with a confirm
// event; a person whose level is write confirms it with revision and ETag,
// exactly once, or cancels it, and its outcome is in the audit log.
//
// KindWrite, Tool.Prepare and Tool.Execute (registry.go) are a write tool's
// parts.

// MaxWriteBytes bounds a write's arguments, which are kept with the
// conversation it waits in.
const MaxWriteBytes = 256 << 10

// The statuses of a write. A write is pending until the person decides;
// then it is applied, cancelled, expired when the config changed since it
// was checked, or failed when it could not be made.
const (
	WritePending   = "pending"
	WriteApplied   = "applied"
	WriteCancelled = "cancelled"
	WriteExpired   = "expired"
	WriteFailed    = "failed"
)

// Write is a change a write tool prepared and did not make: what the panel
// shows the person, what the conversation keeps until they decide, and what
// the confirm or cancel names by its ID and revision.
type Write struct {
	ID string `json:"id"`
	// Tool is the write tool that prepared it, and Summary what the change
	// does, in a few words.
	Tool    string `json:"tool"`
	Summary string `json:"summary,omitempty"`
	Created int64  `json:"created"`
	// Revision counts what changed the write since it was shown; a confirm
	// names the revision it saw.
	Revision int `json:"revision"`
	// Args are the call's arguments, kept to make the write after a
	// restart; the panel is shown them redacted.
	Args json.RawMessage `json:"args,omitempty"`
	// Method, Path, Query, Body, BodyFormat and IfMatch are the Admin API
	// request an admin_exec write makes, for the panel's card (admin_exec.go);
	// the panel is shown them redacted.
	Method     string `json:"method,omitempty"`
	Path       string `json:"path,omitempty"`
	Query      string `json:"query,omitempty"`
	Body       string `json:"body,omitempty"`
	BodyFormat string `json:"body_format,omitempty"`
	IfMatch    string `json:"if_match,omitempty"`
	// Member, when not "", is the cluster member the request runs on, when
	// this fit manages others.
	Member string `json:"member,omitempty"`
	// Members are the config's top-level members it writes, and Diff the
	// change in each of diffFormats.
	Members []string          `json:"members,omitempty"`
	Diff    map[string]string `json:"diff,omitempty"`
	// Valid and Problems are the check of the change.
	Valid    bool              `json:"valid"`
	Problems []validationError `json:"problems,omitempty"`
	// BaseVersion and BaseETag are the config the change was checked on: a
	// confirm whose config moved on is answered 412, and nothing is saved.
	// An admin_exec write names neither: its request is no config change.
	BaseVersion uint64 `json:"base_version,omitempty"`
	BaseETag    string `json:"base_etag,omitempty"`
	// Status is pending until the person decides; then applied, cancelled,
	// expired or failed. Version is the config version an applied write
	// made, StatusCode the status the Admin API answered an admin_exec one,
	// Result what the model was told it did, and Error why it did not.
	Status     string `json:"status"`
	Version    uint64 `json:"version,omitempty"`
	StatusCode int    `json:"status_code,omitempty"`
	Result     string `json:"result,omitempty"`
	Error      string `json:"error,omitempty"`
}

// clone returns a copy of w, so that what is kept cannot be changed by a
// page or a tool holding the view.
func (w *Write) clone() *Write {
	if w == nil {
		return nil
	}
	q := *w
	q.Args = slices.Clone(w.Args)
	q.Members = slices.Clone(w.Members)
	q.Problems = slices.Clone(w.Problems)
	if w.Diff != nil {
		q.Diff = make(map[string]string, len(w.Diff))
		for k, v := range w.Diff {
			q.Diff[k] = v
		}
	}
	return &q
}

// bytes is about the size of w as the conversation keeps it.
func (w *Write) bytes() int {
	n := 160 + len(w.ID) + len(w.Tool) + len(w.Summary) + len(w.Args) + len(w.Method) + len(w.Path) + len(w.Query) +
		len(w.Body) + len(w.BodyFormat) + len(w.IfMatch) + len(w.Result) + len(w.Error) + len(w.BaseETag)
	for _, m := range w.Members {
		n += len(m) + 4
	}
	for k, v := range w.Diff {
		n += len(k) + len(v) + 8
	}
	for _, p := range w.Problems {
		n += len(p.Path) + len(p.Msg) + 8
	}
	return n
}

// Written is what a write made: the model's result, and the config version
// it made, when it made one, or the status the Admin API answered an
// admin_exec write.
type Written struct {
	Version uint64
	Text    string
	Status  int
}

// staleError says a write was not made because the config changed since
// Prepare checked it: a confirm answers it 412, and the write expires.
type staleError struct{ msg string }

func (e *staleError) Error() string { return e.msg }

// errWriteStale is the error a write tool's Execute returns when its config
// changed since Prepare: the write expires, nothing is saved, and the model
// is told to read the config again.
func errWriteStale(msg string) error { return &staleError{msg: msg} }

// viewWrite returns w as the panel sees it: arguments and an exec's request
// and result redacted, and nothing else changed.
func (a *Assistant) viewWrite(red *redactor, w *Write) *Write {
	if w == nil {
		return nil
	}
	v := w.clone()
	v.Args = json.RawMessage(red.text(string(w.Args)))
	v.Path, v.Query, v.Body, v.Result = red.text(w.Path), red.text(w.Query), red.text(w.Body), red.text(w.Result)
	return v
}

// executeWrite makes w with t, on the console's pool, once it is decided: at
// once when the user's confirm_writes is off, or after the person confirms
// it. It runs to its end once begun, whatever the browser does.
func (a *Assistant) executeWrite(t *Tool, call *Call, w *Write, inChat bool) (*Written, error) {
	if t == nil || t.Execute == nil {
		return nil, fmt.Errorf("the tool %s is not here any more, so the write was not made", w.Tool)
	}
	exec := &Call{Context: context.Background(), Args: w.Args, User: call.User, Level: call.Level, Settings: call.Settings,
		Conversation: call.Conversation, inChat: inChat, a: a}
	out, err := t.Execute(exec, w)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = &Written{}
	}
	return out, nil
}

// stageWrite keeps w with the chat's conversation for the person to confirm
// or cancel; it says nothing changed yet. A write already pending there is
// replaced: a conversation waits on one write at a time.
func (a *Assistant) stageWrite(c *chat, w *Write) error {
	if len(w.Args) > MaxWriteBytes {
		return fmt.Errorf("the write's arguments are larger than %d bytes: change parts of large members with ops", MaxWriteBytes)
	}
	if w.Revision == 0 {
		w.Revision = 1
	}
	if w.Status == "" {
		w.Status = WritePending
	}
	a.chats.mu.Lock()
	conv := a.userLocked(c.user).conversation(c.conv.ID)
	if conv == nil {
		a.chats.mu.Unlock()
		return errNoConversation
	}
	conv.Write, conv.WriteNote, conv.Updated = w, "", nowMs()
	a.chats.mu.Unlock()
	c.setStaged(w)
	a.saveChats(c.user)
	return nil
}

// writeCall makes the write a write tool prepared: at once when the user's
// confirm_writes is off, or when it changes nothing (an admin_exec GET), else
// kept with the conversation and ended with a confirm event, and says what
// the model is told.
func (c *chat) writeCall(call *Call, t *Tool, w *Write) (string, error) {
	switch {
	case len(w.Args) > MaxWriteBytes:
		return "", fmt.Errorf("the write's arguments are larger than %d bytes: change parts of large members with ops", MaxWriteBytes)
	case c.isEnded():
		return "", errors.New("the chat was stopped, and the write was not made")
	case call.expired != nil && call.expired.Load():
		return "", errors.New("the write took too long, and was not made")
	case !c.a.Settings().ConfirmWrites(c.user) || adminExecRead(w):
		out, err := c.a.executeWrite(t, call, w, true)
		if err != nil {
			c.a.auditWrite(c.user, c.conv.ID, w, OutcomeFailed, execFailure(err), err.Error())
			return "", err
		}
		c.a.auditWrite(c.user, c.conv.ID, w, OutcomeApplied, out, "")
		return out.Text, nil
	}
	if err := c.a.stageWrite(c, w); err != nil {
		return "", err
	}
	return jsonText(map[string]any{"write": w.ID, "status": WritePending, "revision": w.Revision, "base_version": w.BaseVersion,
		"note": "The write is kept for " + c.user + " to confirm or cancel in the panel: it has changed nothing yet."}), nil
}

// settleWrite sets w's status in its conversation, and the note the model
// is told next, and returns a copy of the write as the panel sees it. The
// write is replaced, never changed in place: what the conversation keeps has
// already been handed to the saver and to GET /api/conversations/{id}, which
// encode it outside a.chats.mu (setProposal does the same). A write that is
// no longer the conversation's is left as it is, and nil returned.
func (a *Assistant) settleWrite(user, convID string, w *Write, status string, out *Written, detail string) *Write {
	a.chats.mu.Lock()
	u := a.userLocked(user)
	conv := u.conversation(convID)
	var v *Write
	if conv != nil && conv.Write != nil && conv.Write.ID == w.ID && conv.Write.Revision == w.Revision {
		v = conv.Write.clone()
		v.Status, v.Error = status, detail
		if out != nil {
			v.Version, v.Result, v.StatusCode = out.Version, out.Text, out.Status
		}
		conv.Write = v
		conv.WriteNote = writeNoteFor(v)
		conv.Updated = nowMs()
	}
	a.chats.mu.Unlock()
	if v != nil {
		a.saveChats(user)
	}
	return v.clone()
}

// maxWriteNoteResult bounds what a decided exec's note carries of its result
// or its error into the conversation's prompt, which every later call
// repeats: the panel keeps the whole result.
const maxWriteNoteResult = 1024

// writeNoteFor says what the model is told of a write once it is decided.
func writeNoteFor(w *Write) string {
	who := writeName(w)
	switch w.Status {
	case WriteApplied:
		if w.Tool == ToolAdminExec {
			return fmt.Sprintf("The %s was confirmed and made: the Admin API answered %d. Its result: %s", who, w.StatusCode, clip(w.Result, maxWriteNoteResult))
		}
		return fmt.Sprintf("The write %s was confirmed and saved as config version %d.", who, w.Version)
	case WriteCancelled:
		if w.Tool == ToolAdminExec {
			return fmt.Sprintf("The %s was cancelled: nothing was sent.", who)
		}
		return fmt.Sprintf("The write %s was cancelled: nothing changed.", who)
	case WriteExpired:
		return fmt.Sprintf("The write %s was not saved: %s", who, w.Error)
	case WriteFailed:
		if w.Tool == ToolAdminExec {
			return fmt.Sprintf("The write %s failed: %s", who, clip(w.Error, maxWriteNoteResult))
		}
		return fmt.Sprintf("The write %s failed: %s", who, w.Error)
	}
	return ""
}

// writeName names a write for the model: its tool and summary, or an exec's
// method, path, query and member.
func writeName(w *Write) string {
	var s string
	if w.Tool == ToolAdminExec {
		s = ToolAdminExec + " " + w.Method + " " + w.Path
		if w.Query != "" {
			s += "?" + w.Query
		}
		if w.Member != "" {
			s += " on the member " + w.Member
		}
	} else {
		s = w.Tool
	}
	if w.Summary != "" {
		s += " (" + clip(w.Summary, maxSummaryBytes) + ")"
	}
	return s
}

// auditWrite adds the audit entry of a write that was made, or tried to be:
// its user, conversation, tool, members, version and result, or for an
// admin_exec write its method, path, the API's status and its answer.
func (a *Assistant) auditWrite(user, conv string, w *Write, outcome string, out *Written, detail string) {
	e := AuditEntry{User: user, Kind: AuditWrite, Conversation: conv, Tool: w.Tool, Members: slices.Clone(w.Members),
		Outcome: outcome, Detail: detail}
	if out != nil {
		e.Version = out.Version
	}
	if w.Tool == ToolAdminExec {
		e.Kind, e.Method, e.Path, e.Query, e.Member = AuditExec, w.Method, clip(w.Path, maxAuditPath), clip(w.Query, maxAuditPath), w.Member
		if out != nil {
			e.Status, e.Result = out.Status, clip(out.Text, maxAuditResult)
		}
	}
	a.Audit(e)
}

// writeOf returns user's conversation conv and a copy of the write id it
// keeps. A status not 0 refuses the call with its message: the write is not
// there (404), or the conversation is answering (409).
func (a *Assistant) writeOf(user, id, convID string) (conv *Conversation, w *Write, status int, msg string) {
	a.chats.mu.Lock()
	defer a.chats.mu.Unlock()
	u := a.userLocked(user)
	switch {
	case convID != "":
		conv = u.conversation(convID)
		if conv == nil {
			return nil, nil, 404, "no conversation " + convID
		}
	default:
		for _, c := range u.convs {
			if c.Write != nil && c.Write.ID == id {
				conv = c
				break
			}
		}
		if conv == nil {
			return nil, nil, 404, "no conversation keeps the write " + id
		}
	}
	if conv.Write == nil || conv.Write.ID != id {
		return conv, nil, 404, "the conversation does not keep the write " + id
	}
	if conv.busy != nil {
		return conv, nil, 409, "the conversation is answering, and may prepare another write: wait for the answer, or stop it"
	}
	return conv, conv.Write.clone(), 0, ""
}

// writeBody is a confirm's or a cancel's body: the conversation the write is
// in, its revision, and, for a confirm, the config's ETag the person saw.
type writeBody struct {
	Conversation string `json:"conversation"`
	Revision     int    `json:"revision"`
	ETag         string `json:"etag"`
}

// writeAnswer is a confirm's or a cancel's answer.
type writeAnswer struct {
	Outcome string `json:"outcome"`
	Version uint64 `json:"version,omitempty"`
	Error   string `json:"error,omitempty"`
	Write   *Write `json:"write,omitempty"`
}

// writesHandler answers POST /api/writes/{id}/confirm and /cancel: the person
// decides a write the assistant prepared, on the pool.
func (a *Assistant) writesHandler(r *console.Request) {
	rest := strings.TrimPrefix(r.Path, "/api/writes/")
	id, action, _ := strings.Cut(rest, "/")
	if r.Request.Method != "POST" || (action != "confirm" && action != "cancel") {
		_ = console.Error(r.Context, 405, "POST a write's confirm, or its cancel")
		return
	}
	var body writeBody
	if !r.Decode(&body) {
		return
	}
	user := r.User
	r.Go(func() {
		if action == "cancel" {
			a.cancelWrite(r, user, id, body)
			return
		}
		a.confirmWrite(r, user, id, body)
	})
}

// confirmWrite answers POST /api/writes/{id}/confirm: the write the person
// confirmed, at the revision and on the config they saw, is made as user;
// exactly once, and only while the config is still the one it was checked on.
func (a *Assistant) confirmWrite(r *console.Request, user, id string, body writeBody) {
	s := a.Settings()
	if level := a.Level(s, user); levelRank(level) < levelRank(config.AssistantWrite) {
		_ = r.JSON(403, writeAnswer{Outcome: OutcomeRefused,
			Error: fmt.Sprintf("%s's level is %s: only a user whose level is write confirms a write", user, level)})
		return
	}
	if body.Revision == 0 {
		_ = r.JSON(400, writeAnswer{Outcome: OutcomeRefused, Error: "a confirm names the write's revision"})
		return
	}
	// One confirm at a time: two of one write make it once.
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	conv, w, status, msg := a.writeOf(user, id, body.Conversation)
	if w == nil {
		_ = r.JSON(status, writeAnswer{Outcome: OutcomeRefused, Error: msg})
		return
	}
	// A config change names the ETag it was checked on; an admin_exec request
	// is no config change, and names none.
	view := func() *Write { return a.viewWrite(a.redactor(s), w) }
	switch {
	case w.Status != WritePending:
		_ = r.JSON(409, writeAnswer{Outcome: OutcomeRefused, Write: view(),
			Error: fmt.Sprintf("the write was already %s: it is made once", w.Status)})
		return
	case body.Revision != w.Revision:
		_ = r.JSON(409, writeAnswer{Outcome: OutcomeRefused, Write: view(),
			Error: "the write changed since it was confirmed: review it again"})
		return
	case w.BaseETag != "" && body.ETag == "":
		_ = r.JSON(400, writeAnswer{Outcome: OutcomeRefused, Write: view(), Error: "a confirm names the config's ETag it saw"})
		return
	case w.BaseETag != "" && body.ETag != w.BaseETag:
		_ = r.JSON(409, writeAnswer{Outcome: OutcomeRefused, Write: view(),
			Error: "the ETag is not the one this write was checked on: review it again"})
		return
	}
	// The config it was checked on, which a change elsewhere made stale. A
	// proposal_apply is the panel's apply, which offers a stale proposal again
	// itself, with its own reason, so its Execute makes that check: this one
	// would expire the write before it could.
	if w.BaseETag != "" && w.Tool != ToolProposalApply {
		cur, err := a.currentConfig(context.Background())
		if err != nil {
			_ = r.JSON(502, writeAnswer{Outcome: OutcomeFailed, Error: err.Error()})
			return
		}
		if cur.etag != w.BaseETag {
			msg := fmt.Sprintf("the config changed since this write was checked (version %d is now %d): nothing was saved; read it again and prepare the write again", w.BaseVersion, cur.version)
			a.expireWrite(r, user, conv.ID, w, msg)
			return
		}
	}
	t := a.registry.Tool(w.Tool)
	call := &Call{Context: context.Background(), Args: w.Args, User: user, Level: a.Level(s, user), Settings: s, Conversation: conv.ID, a: a}
	out, err := a.executeWrite(t, call, w, false)
	if err != nil {
		var se *staleError
		if errors.As(err, &se) {
			a.expireWrite(r, user, conv.ID, w, se.Error())
			return
		}
		failed := execFailure(err)
		v := a.settleWrite(user, conv.ID, w, WriteFailed, failed, err.Error())
		a.auditWrite(user, conv.ID, w, OutcomeFailed, failed, err.Error())
		a.o.Logf("console: %q: the write %s (%s) failed: %s", user, w.ID, w.Tool, err.Error())
		_ = r.JSON(422, writeAnswer{Outcome: OutcomeFailed, Error: err.Error(), Write: a.viewWrite(a.redactor(s), v)})
		return
	}
	v := a.settleWrite(user, conv.ID, w, WriteApplied, out, "")
	a.auditWrite(user, conv.ID, w, OutcomeApplied, out, "")
	if w.Tool == ToolAdminExec {
		a.o.Logf("console: %q: the exec %s %s was confirmed: the Admin API answered %d", user, w.Method, w.Path, out.Status)
	} else {
		a.o.Logf("console: %q: the write %s (%s) was confirmed: config version %d", user, w.ID, w.Tool, out.Version)
	}
	_ = r.JSON(200, writeAnswer{Outcome: OutcomeApplied, Version: out.Version, Write: a.viewWrite(a.redactor(s), v)})
}

// expireWrite answers a confirm whose config changed since the write was
// checked: nothing is saved, the write expires, and the log says why.
func (a *Assistant) expireWrite(r *console.Request, user, convID string, w *Write, msg string) {
	v := a.settleWrite(user, convID, w, WriteExpired, nil, msg)
	a.auditWrite(user, convID, w, OutcomeExpired, &Written{Version: w.BaseVersion}, msg)
	a.o.Logf("console: %q: the write %s (%s) expired: %s", user, w.ID, w.Tool, msg)
	_ = r.JSON(412, writeAnswer{Outcome: OutcomeExpired, Error: msg, Write: a.viewWrite(a.redactor(a.Settings()), v)})
}

// cancelWrite answers POST /api/writes/{id}/cancel: the write is dropped,
// and nothing else changes. The config's ETag is not needed: cancelling
// changes nothing, even when the config moved on.
func (a *Assistant) cancelWrite(r *console.Request, user, id string, body writeBody) {
	s := a.Settings()
	if level := a.Level(s, user); levelRank(level) < levelRank(config.AssistantWrite) {
		_ = r.JSON(403, writeAnswer{Outcome: OutcomeRefused,
			Error: fmt.Sprintf("%s's level is %s: only a user whose level is write cancels a write", user, level)})
		return
	}
	if body.Revision == 0 {
		_ = r.JSON(400, writeAnswer{Outcome: OutcomeRefused, Error: "a cancel names the write's revision"})
		return
	}
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	conv, w, status, msg := a.writeOf(user, id, body.Conversation)
	if w == nil {
		_ = r.JSON(status, writeAnswer{Outcome: OutcomeRefused, Error: msg})
		return
	}
	switch {
	case w.Status != WritePending:
		_ = r.JSON(409, writeAnswer{Outcome: OutcomeRefused, Write: a.viewWrite(a.redactor(s), w),
			Error: fmt.Sprintf("the write was already %s: it is made once", w.Status)})
		return
	case body.Revision != w.Revision:
		_ = r.JSON(409, writeAnswer{Outcome: OutcomeRefused, Write: a.viewWrite(a.redactor(s), w),
			Error: "the write changed since it was confirmed: review it again"})
		return
	}
	v := a.settleWrite(user, conv.ID, w, WriteCancelled, nil, "")
	a.auditWrite(user, conv.ID, w, OutcomeCancelled, nil, "")
	a.o.Logf("console: %q: the write %s (%s) was cancelled: nothing changed", user, w.ID, w.Tool)
	_ = r.JSON(200, writeAnswer{Outcome: OutcomeCancelled, Write: a.viewWrite(a.redactor(s), v)})
}
