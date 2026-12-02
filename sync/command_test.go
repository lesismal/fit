package fitsync

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSyncRunConfigErrors: fit sync run exits 1 when the config cannot be
// read or has no sync.
func TestSyncRunConfigErrors(t *testing.T) {
	dir := t.TempDir()
	nosync := filepath.Join(dir, "nosync.json")
	if err := os.WriteFile(nosync, []byte(`{"listeners": [{"name": "web", "address": ":0"}], "routes": [{"handler": {"module": "respond"}}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ conf, stderr string }{
		{filepath.Join(dir, "none.json"), "fit sync run: "},
		{nosync, "has no sync"},
	} {
		var out, errOut bytes.Buffer
		if code := syncRun(context.Background(), []string{"-c", c.conf, "p"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), c.stderr) {
			t.Errorf("%s: %d %q", c.conf, code, errOut.String())
		}
	}
}
