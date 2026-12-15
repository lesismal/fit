package assistant

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lesismal/fit/assistant/internal/fakeapi"
	"github.com/lesismal/fit/config"
)

// pageSavePage is the page context of a page that edits routes and has unsaved
// changes page_save may save.
const pageSavePage = `{"module": "gw.http", "page": "routes", "title": "Routes",
	"editable": {"members": ["routes"], "formats": ["conf", "yaml", "json"], "tab": "ui", "unsaved": true}}`

// TestPageSaveTool: page_save is offered at the write level on a page that
// edits the config; the page runs its own Save and apply, and the answer's
// version and warnings are the call's result. The page is always told to show
// its review dialog for the person to confirm, and the chat notes the
// version.
func TestPageSaveTool(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`,
		fakeapi.Turn{Calls: []fakeapi.Call{call("s1", ToolPageSave, `{}`)}}, fakeapi.Turn{Text: "Saved the page."})
	p := &pageAnswers{f: f.fixture, answer: func(Event) string {
		return `"result": {"version": 2, "warnings": ["a warning"]}`
	}}
	conv := ""
	s := f.chatCtx(context.Background(), `{"message": "save the page", "page": `+pageSavePage+`}`, p.on(&conv))
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	if len(p.calls) != 1 || p.calls[0].Name != ToolPageSave {
		t.Fatalf("the page calls: %+v", p.calls)
	}
	if string(p.calls[0].Arguments) != `{"confirm":true}` {
		t.Errorf("the page is told to confirm by %s, and confirmations are on", p.calls[0].Arguments)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || res[0].Error || !strings.Contains(res[0].Content, `"version":2`) || !strings.Contains(res[0].Content, "a warning") {
		t.Fatalf("the call's result: %+v", res)
	}
	if !fakeapi.HasTool(f.model.Requests()[0], ToolPageSave) {
		t.Error("a write user on a page that edits the config is not offered page_save")
	}
	if sys := fakeapi.System(f.model.Requests()[0]); !strings.Contains(sys, "Saving the page:") || !strings.Contains(sys, "page_save") {
		t.Errorf("the prompt does not say how to save the page: %s", sys)
	}
}

// TestPageSaveWaitsForThePerson: page_save is not cut off by the page tools'
// timeout while the person takes their time to confirm the page's review: the
// chat waits, and the answer's version and warnings still reach the model.
func TestPageSaveWaitsForThePerson(t *testing.T) {
	old := pageTimeout
	pageTimeout = 150 * time.Millisecond
	defer func() { pageTimeout = old }()
	f := startProposals(t, `"default_level": "write"`,
		fakeapi.Turn{Calls: []fakeapi.Call{call("s1", ToolPageSave, `{}`)}}, fakeapi.Turn{Text: "Saved."})
	p := &pageAnswers{f: f.fixture, answer: func(Event) string {
		time.Sleep(400 * time.Millisecond) // the person confirms the page's review, slower than the page tools' timeout
		return `"result": {"version": 2, "warnings": ["a warning"]}`
	}}
	conv := ""
	s := f.chatCtx(context.Background(), `{"message": "save it", "page": `+pageSavePage+`}`, p.on(&conv))
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || res[0].Error || !strings.Contains(res[0].Content, `"version":2`) || !strings.Contains(res[0].Content, "a warning") {
		t.Fatalf("a page that answered after the page tools' timeout: %+v", res)
	}
}

// TestPageSaveConfirmWritesIgnored: a settings document that still says
// confirm_writes false no longer turns the page's review off: the page is
// always told to confirm the save.
func TestPageSaveConfirmWritesIgnored(t *testing.T) {
	f := startProposals(t, `"users": [{"username": "ada", "level": "write", "confirm_writes": false}]`,
		fakeapi.Turn{Calls: []fakeapi.Call{call("s1", ToolPageSave, `{}`)}}, fakeapi.Turn{Text: "Saved."})
	p := &pageAnswers{f: f.fixture, answer: func(Event) string { return `"result": {"version": 2}` }}
	conv := ""
	if s := f.chatCtx(context.Background(), `{"message": "save it", "page": `+pageSavePage+`}`, p.on(&conv)); s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	if len(p.calls) != 1 || string(p.calls[0].Arguments) != `{"confirm":true}` {
		t.Fatalf("the page calls: %+v", p.calls)
	}
}

// TestPageSaveNoPage: with no page open, page_save is not offered, and a call
// of it is refused, saying no page edits the config to save.
func TestPageSaveNoPage(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`,
		fakeapi.Turn{Calls: []fakeapi.Call{call("s1", ToolPageSave, `{}`)}}, fakeapi.Turn{Text: "There is no page to save."})
	s := f.chat(`{"message": "save the page"}`)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !strings.Contains(res[0].Content, "no open page edits the config") {
		t.Fatalf("the call's result: %+v", res)
	}
	if fakeapi.HasTool(f.model.Requests()[0], ToolPageSave) {
		t.Error("page_save is offered with no page open")
	}
	if len(s.of(EventPageCall)) != 0 {
		t.Error("page_save asked a page that is not open")
	}
}

// TestPageSaveFailure: the page's own errors are the call's failure, and reach
// the model.
func TestPageSaveFailure(t *testing.T) {
	f := startProposals(t, `"default_level": "write"`,
		fakeapi.Turn{Calls: []fakeapi.Call{call("s1", ToolPageSave, `{}`)}}, fakeapi.Turn{Text: "It was not saved."})
	p := &pageAnswers{f: f.fixture, answer: func(Event) string {
		return `"error": "the config changed while the page was open: re-read it before saving"`
	}}
	conv := ""
	s := f.chatCtx(context.Background(), `{"message": "save it", "page": `+pageSavePage+`}`, p.on(&conv))
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !strings.Contains(res[0].Content, "the config changed while the page was open") {
		t.Fatalf("the call's result: %+v", res)
	}
}

// TestPageSaveLowLevel: a user below the write level is offered no page_save,
// and a call of it says the level it needs.
func TestPageSaveLowLevel(t *testing.T) {
	f := startProposals(t, `"default_level": "edit"`,
		fakeapi.Turn{Calls: []fakeapi.Call{call("s1", ToolPageSave, `{}`)}}, fakeapi.Turn{Text: "I cannot save that."})
	s := f.chatCtx(context.Background(), `{"message": "save it", "page": `+pageSavePage+`}`, nil)
	if s.end == nil || s.end.Reason != ReasonAnswer {
		t.Fatalf("%+v %s", s.end, s.err)
	}
	res := s.of(EventToolResult)
	if len(res) != 1 || !res[0].Error || !strings.Contains(res[0].Content, "ada's level is edit") ||
		!strings.Contains(res[0].Content, "needs the level write") {
		t.Fatalf("the call's result: %+v", res)
	}
	if fakeapi.HasTool(f.model.Requests()[0], ToolPageSave) {
		t.Error("page_save is offered below the write level")
	}
	// The page's write-level prompt says how to save; an edit-level one must
	// not, or it would tell the model to call a tool it does not have.
	if sys := fakeapi.System(f.model.Requests()[0]); strings.Contains(sys, "use page_save") || strings.Contains(sys, "Saving the page:") ||
		strings.Contains(sys, "Call it when the person asks you to save") {
		t.Errorf("the page save prompt is shown below the write level: %s", sys)
	}
}

// TestCheckPageSave: the check before the page gets a page_save call refuses a
// page that does not edit the config, and tells a page that does to confirm
// the save with its review, whatever a settings document saved with
// confirm_writes says.
func TestCheckPageSave(t *testing.T) {
	on := toolsAssistant(t, &config.Config{}, func(o *Options) {
		o.Settings = &config.Assistant{Users: []config.AssistantUser{{Username: "ada", Level: config.AssistantWrite}}}
	})
	oldSettings, err := config.LoadAssistant([]byte(`{"users": [{"username": "ada", "level": "write", "confirm_writes": false}]}`),
		&config.Console{Users: []config.ConsoleUser{{Username: "ada"}}})
	if err != nil {
		t.Fatal(err)
	}
	old := toolsAssistant(t, &config.Config{}, func(o *Options) { o.Settings = oldSettings })
	call := func(a *Assistant, page string) *Call {
		return &Call{User: "ada", Level: config.AssistantWrite, Settings: a.Settings(), a: a,
			Page: &PageContext{Editable: json.RawMessage(page)}}
	}
	if _, err := checkPageSave(call(on, ``)); err == nil || !strings.Contains(err.Error(), "no open page edits the config") {
		t.Errorf("no page: %v", err)
	}
	if _, err := checkPageSave(call(on, `{"members": []}`)); err == nil || !strings.Contains(err.Error(), "no open page edits the config") {
		t.Errorf("a page with no members: %v", err)
	}
	got, err := checkPageSave(call(on, `{"members": ["routes"], "unsaved": true}`))
	if err != nil || got != `{"confirm":true}` {
		t.Errorf("a page that edits the config: %q %v", got, err)
	}
	got, err = checkPageSave(call(old, `{"members": ["routes"], "unsaved": true}`))
	if err != nil || got != `{"confirm":true}` {
		t.Errorf("with an old confirm_writes: %q %v", got, err)
	}
}
