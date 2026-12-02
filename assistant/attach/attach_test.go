package attach

import (
	"testing"

	"github.com/lesismal/fit/assistant"
	"github.com/lesismal/fit/cluster"
	"github.com/lesismal/fit/module"
)

// What a manager of other fits hands the console as the assistant's
// Cluster (admin.ConsoleExtras) is an assistant.Cluster: New asserts it.
var _ assistant.Cluster = (*cluster.AssistantAPI)(nil)

// Importing the package registers the console's assistant.
func TestRegistered(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no assistant was registered before")
		}
	}()
	module.RegisterAssistant(New)
}
