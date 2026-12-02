package admin

// The tests serve the media pages, the vod, media_tokens and websockify
// handlers, and the assistant, which their own packages add to the Admin
// API and the console (module.RegisterAdmin, RegisterConsole and
// RegisterAssistant): package admin imports none of them.
import (
	"testing"

	_ "github.com/lesismal/fit/assistant/attach"
	_ "github.com/lesismal/fit/handler/mediatokens"
	_ "github.com/lesismal/fit/handler/vod"
	_ "github.com/lesismal/fit/handler/websockify"
	_ "github.com/lesismal/fit/streaming"
)

// A console that no module package adds to sets neither Sources nor
// StreamBody, as app/console reads a nil one as none.
func TestConsoleNoAdditions(t *testing.T) {
	cs := &Console{}
	if cs.sources() != nil || cs.streamBody() != nil {
		t.Error("a console without additions")
	}
}
