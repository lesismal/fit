package module

import (
	"testing"

	"github.com/lesismal/fit/app/console"
)

// fakeAssistant is an Assistant of no use but the registry's.
type fakeAssistant struct{ level string }

func (a fakeAssistant) Module() *console.Module                  { return nil }
func (a fakeAssistant) Endpoints() map[string]console.Handler    { return nil }
func (a fakeAssistant) Level(string) string                      { return a.level }
func (a fakeAssistant) Enabled() bool                            { return true }
func (a fakeAssistant) Audit(user, op string, args any, e error) {}
func (a fakeAssistant) Close()                                   {}

// The console's registries: an assistant, once; additions, by name.
func TestConsoleRegistries(t *testing.T) {
	if a := NewAssistant(AssistantOptions{}); a != nil {
		t.Fatalf("an assistant with none registered: %v", a)
	}
	panics := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s did not panic", name)
			}
		}()
		fn()
	}
	panics("a nil assistant", func() { RegisterAssistant(nil) })
	RegisterAssistant(func(o AssistantOptions) Assistant { return fakeAssistant{level: "ask"} })
	panics("a second assistant", func() { RegisterAssistant(func(AssistantOptions) Assistant { return nil }) })
	if a := NewAssistant(AssistantOptions{}); a == nil || a.Level("x") != "ask" {
		t.Errorf("the assistant registered: %v", a)
	}

	add := func(host AdminHost) ConsoleAddition { return ConsoleAddition{} }
	panics("no name", func() { RegisterConsole(ConsoleExtension{New: add}) })
	panics("no New", func() { RegisterConsole(ConsoleExtension{Name: "b"}) })
	RegisterConsole(ConsoleExtension{Name: "b", New: add})
	RegisterConsole(ConsoleExtension{Name: "a", New: add})
	panics("a name twice", func() { RegisterConsole(ConsoleExtension{Name: "a", New: add}) })
	if exts := ConsoleExtensions(); len(exts) != 2 || exts[0].Name != "a" || exts[1].Name != "b" {
		t.Errorf("%v", exts)
	}
}
