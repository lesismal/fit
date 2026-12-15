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
		"it always ends your turn with a confirmation card", "Never say it is saved until they apply it",
		"the members and their new values, or the summary of the diff",
		"it always waits for their confirmation on the card", "never say it is applied before they confirm",
		"the page always lists its changes and asks the person to confirm before it saves",
		"config_validate", "[redacted]", "report the new config version"} {
		if !strings.Contains(sys, want) {
			t.Errorf("the write prompt lacks %q: %s", want, sys)
		}
	}
	// A save is never promised without the person's confirmation.
	for _, gone := range []string{"confirmations are on", "confirmations are off", "saved at once", "is made at once",
		"unless their confirmations"} {
		if strings.Contains(sys, gone) {
			t.Errorf("the write prompt still says %q: %s", gone, sys)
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

// TestAdminExecPrompt: the write prompt says when admin_exec is the tool to call — the read tools first, the state read
// before a change, and its summary telling the person what the request does and changes — that a GET runs at once, and
// which paths it is refused for, so the model neither guesses a state nor reaches a protected path.
func TestAdminExecPrompt(t *testing.T) {
	sys := systemPrompt(promptParts{level: config.AssistantWrite})
	for _, want := range []string{
		"admin_exec calls the Admin API in process",
		"Its summary says what the request does and what it changes",
		"a GET changes nothing and runs at once",
		"a change it makes always waits for the person's confirmation in the panel",
		"before or with the call, say what the request will do and change, with its method, path, query and body",
		"never say it is made before they confirm",
		"Read the state with the read tools before you change it",
		"call admin_exec for what none of them does",
		"When it answers 409 or 412, or fails",
		"read the state again, say what failed and whether anything changed",
		"make the request once more",
		"the paths that issue or revoke tokens",
		"change the Admin API's own listener or tunnel",
		"import or export a whole config",
		"change a manager's records",
	} {
		if !strings.Contains(sys, want) {
			t.Errorf("the write prompt lacks %q: %s", want, sys)
		}
	}
}

// TestClusterPromptAdminExec: on a manager the prompt says admin_exec's member runs the request through the manager,
// with the member's roles and the manager's gates, and that the change is recorded in the cluster audit log.
func TestClusterPromptAdminExec(t *testing.T) {
	sys := systemPrompt(promptParts{level: config.AssistantWrite, cluster: true})
	for _, want := range []string{
		"admin_exec, at the write level, also takes member",
		"a GET on a member runs as its viewer, any other method as its admin",
		"a write only while this manager can write its members and the member runs this manager's version",
		"each such change is in the cluster audit log",
	} {
		if !strings.Contains(sys, want) {
			t.Errorf("the manager prompt lacks %q: %s", want, sys)
		}
	}
	if local := systemPrompt(promptParts{level: config.AssistantWrite}); strings.Contains(local, "also takes member") {
		t.Errorf("the prompt of a fit that manages no one tells of a member: %s", local)
	}
}
