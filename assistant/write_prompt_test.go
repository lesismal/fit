package assistant

import (
	"strings"
	"testing"

	"github.com/lesismal/fit/config"
)

// TestWritePrompt: the system prompt at the write level says what each write
// tool is for, the order to use them in (read, check when needed, write once,
// report the version, re-read when stale), the confirmations and the safety
// boundary; below write it says nothing of them, and the page's saving
// section shows only while page_save is offered.
func TestWritePrompt(t *testing.T) {
	sys := systemPrompt(promptParts{level: config.AssistantWrite})
	for _, want := range []string{"Writes: at the write level", "config_write", "proposal_apply", "page_save", "admin_exec",
		"confirmations are on", "confirmations are off", "config_validate", "[redacted]", "report the new config version"} {
		if !strings.Contains(sys, want) {
			t.Errorf("the write prompt lacks %q: %s", want, sys)
		}
	}
	if low := systemPrompt(promptParts{level: config.AssistantPropose}); strings.Contains(low, "Writes: at the write level") {
		t.Errorf("the propose prompt tells of writing: %s", low)
	}
	// The base prompt names every write tool it says saves changes, at every
	// level it is given to.
	if base := systemPrompt(promptParts{level: config.AssistantRead}); !strings.Contains(base, "write tools (config_write, proposal_apply, page_save, admin_exec)") {
		t.Errorf("the base prompt's write tools lack admin_exec: %s", base)
	}
	if noPage := systemPrompt(promptParts{level: config.AssistantWrite, pageEdit: true}); strings.Contains(noPage, "Saving the page:") {
		t.Errorf("the page-save section shows while page_save is not offered: %s", noPage)
	}
	if page := systemPrompt(promptParts{level: config.AssistantWrite, pageEdit: true, pageSave: true}); !strings.Contains(page, "Saving the page:") {
		t.Errorf("the page-save section is missing with page_save: %s", page)
	}
}
