// Package attach gives admin.console its assistant: importing it registers
// the assistant, with its MCP server, as the console's
// (module.RegisterAssistant). Package admin imports neither, so that a fit
// built without this package links none of the assistant's code; fit's own
// build imports it through app/standard. See docs/decisions/038.
package attach

import (
	"encoding/json"

	"github.com/lesismal/fit/app/console"
	"github.com/lesismal/fit/assistant"
	"github.com/lesismal/fit/assistant/mcp"
	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/schema"
)

func init() { module.RegisterAssistant(New) }

// Assistant is the console's assistant and its MCP server.
type Assistant struct {
	ai  *assistant.Assistant
	mcp *mcp.Server
}

// New returns the assistant o describes, with its MCP server at /mcp.
func New(o module.AssistantOptions) module.Assistant {
	ao := assistant.Options{Engine: o.Engine, Settings: o.Settings, Console: o.Console, Config: o.Config, Logf: o.Logf,
		// The tools read through the Admin API's endpoints, in process, as
		// the workbench's pages do; they change nothing.
		API: o.API, Schema: o.Schema, SchemaZh: o.SchemaZh, Validate: o.Validate, Logs: o.Logs, LevelCap: o.LevelCap}
	if c, ok := o.Cluster.(assistant.Cluster); ok {
		ao.Cluster = c
	}
	if o.Store != nil {
		ao.Store = o.Store
	}
	// The settings, the store and the tools are the assistant's own: New
	// fails only on a duplicate tool or a broken built-in skill.
	ai, err := assistant.New(ao)
	if err != nil {
		if o.Logf != nil {
			o.Logf("console: the assistant does not start: %v", err)
		}
		return nil
	}
	a := &Assistant{ai: ai}
	mo := mcp.Options{Assistant: a.ai, HasUser: o.HasUser, Docs: schema.Reference, URL: o.URL, Logf: o.Logf}
	if o.Store != nil {
		mo.Store = o.Store
	}
	a.mcp = mcp.New(mo)
	a.ai.Extend(a.mcp.Routes)
	return a
}

// Module is the assistant's module of the workbench.
func (a *Assistant) Module() *console.Module { return a.ai.Module() }

// Endpoints serves the MCP server at /mcp.
func (a *Assistant) Endpoints() map[string]console.Handler {
	return map[string]console.Handler{mcp.Path: a.mcp.Serve}
}

// Level returns user's level as admin.assistant gives it.
func (a *Assistant) Level(user string) string {
	if !a.ai.Enabled() {
		return config.AssistantOff
	}
	return a.ai.Settings().Level(user)
}

// Enabled reports whether the assistant answers, as the Settings page's
// switch has it.
func (a *Assistant) Enabled() bool { return a.ai.Enabled() }

// Close ends the assistant's chats and tests.
func (a *Assistant) Close() { a.ai.Close() }

// Audit writes a change a request made, of a media library's files, from
// the workbench, as the user's.
func (a *Assistant) Audit(user, op string, args any, err error) {
	data, _ := json.Marshal(args)
	e := assistant.AuditEntry{User: user, Source: assistant.SourceWorkbench, Kind: assistant.AuditMedia, Outcome: assistant.OutcomeApplied,
		Calls: []assistant.AuditCall{{Tool: op, Args: string(data), Error: err != nil}}}
	if err != nil {
		e.Outcome, e.Detail = assistant.OutcomeFailed, err.Error()
	}
	a.ai.Audit(e)
}
