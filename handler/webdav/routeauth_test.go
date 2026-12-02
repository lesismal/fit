package webdav

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/lesismal/fit/config"
	_ "github.com/lesismal/fit/middleware/auth"
	"github.com/lesismal/fit/runtime"
)

// A route of a webdav that lets callers write, or has user_dirs, without a
// middleware that authenticates them, compiles with a warning about its
// handler; one with basic_auth, or a read-only one, without.
func TestRouteAuthenticationWarning(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	root := quote(t.TempDir())
	basic := `"middleware": [{"module": "basic_auth", "params": {"users": [{"username": "a", "password_hash": "` + string(hash) + `"}]}}],`
	for _, tc := range []struct {
		what, middleware, params, want string
	}{
		{"writable", ``, ``, "lets anyone who reaches it change the files it serves"},
		{"user_dirs", ``, `, "read_only": true, "user_dirs": true`, "has user_dirs"},
		{"write_users", ``, `, "write_users": ["a"]`, "has write_users"},
		{"read_only", ``, `, "read_only": true`, ""},
		{"basic_auth", basic, ``, ""},
	} {
		doc := `{"listeners": [{"name": "web", "address": "127.0.0.1:0"}],
  "routes": [{` + tc.middleware + ` "handler": {"module": "webdav", "params": {"root": ` + root + tc.params + `}}}]}`
		c, err := config.Load([]byte(doc))
		if err != nil {
			t.Fatalf("%s: %v", tc.what, err)
		}
		g, err := runtime.Compile(c, runtime.Env{})
		if err != nil {
			t.Fatalf("%s: %v", tc.what, err)
		}
		g.Release()
		ws := c.Warnings()
		if tc.want == "" {
			if len(ws) != 0 {
				t.Errorf("%s: warnings %v", tc.what, ws)
			}
			continue
		}
		if len(ws) != 1 || !strings.Contains(ws[0].Error(), tc.want) || ws[0].Path != "routes[0].handler.module" || ws[0].Line == 0 {
			t.Errorf("%s: warnings %v, want one about %q", tc.what, ws, tc.want)
		}
	}
}
