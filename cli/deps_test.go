package cli

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// optional are the packages fit's command line and Admin API must not link:
// what modules/standard, app/standard and provider/standard import, with
// the packages under them, but app, the framework of roles; and the
// assistant, which only the console uses. A build with fewer modules has
// none of the others' code only while package cli, through admin, imports
// none of them: a module's package adds to fit with module.RegisterAdmin,
// RegisterCommand and RegisterConfigCheck instead (docs/decisions/038).
func optional(t *testing.T) []string {
	t.Helper()
	out := goList(t, "-f", `{{join .Imports "\n"}}`, "../modules/standard", "../app/standard", "../provider/standard")
	pkgs := []string{"github.com/lesismal/fit/assistant"}
	for _, p := range out {
		if p != "github.com/lesismal/fit/app" {
			pkgs = append(pkgs, p)
		}
	}
	return pkgs
}

// pendingDeps are the optional packages still linked, each until the step
// of docs/decisions/038 that moves its code out of cli and admin removes
// it here.
var pendingDeps = []string{
	// Step 1, bittorrent.
	"github.com/lesismal/fit/bittorrent",
	"github.com/lesismal/fit/bittorrent/tracker",
	"github.com/lesismal/fit/bittorrent/tracker/sharedstore",
	"github.com/lesismal/fit/sync/redis/wire",
	// Step 2, sync.
	"github.com/lesismal/fit/sync",
	// Step 3, media.
	"github.com/lesismal/fit/handler/mediatokens",
	"github.com/lesismal/fit/handler/vod",
	"github.com/lesismal/fit/handler/websockify",
	"github.com/lesismal/fit/mediaauth",
	"github.com/lesismal/fit/medialib",
	"github.com/lesismal/fit/streaming/channels",
	// Step 4, cache.
	"github.com/lesismal/fit/middleware/cache",
	// Step 5, the assistant.
	"github.com/lesismal/fit/assistant",
	"github.com/lesismal/fit/assistant/mcp",
	"github.com/lesismal/fit/assistant/model",
}

func goList(t *testing.T, args ...string) []string {
	t.Helper()
	out, err := exec.Command("go", append([]string{"list"}, args...)...).Output()
	if err != nil {
		var stderr string
		if ee, ok := err.(*exec.ExitError); ok {
			stderr = string(ee.Stderr)
		}
		t.Fatalf("go list %s: %v\n%s", strings.Join(args, " "), err, stderr)
	}
	return strings.Fields(string(out))
}

// TestNoOptionalDeps checks that package cli links none of the optional
// packages: a fit built with only some modules carries none of the others.
func TestNoOptionalDeps(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go list")
	}
	opt := optional(t)
	for _, dep := range goList(t, "-deps", ".") {
		for _, p := range opt {
			if (dep == p || strings.HasPrefix(dep, p+"/")) && !slices.Contains(pendingDeps, dep) {
				t.Errorf("package cli links %s, of optional %s: register it from its own package instead (module.RegisterAdmin, RegisterCommand, RegisterConfigCheck)", dep, p)
			}
		}
	}
}
