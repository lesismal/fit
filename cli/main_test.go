package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runFit(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, plain(out.String()), plain(errOut.String())
}

func TestUsage(t *testing.T) {
	if code, _, stderr := runFit(); code != 2 || !strings.Contains(stderr, "Usage:") {
		t.Fatalf("no args: %d %q", code, stderr)
	}
	if code, stdout, _ := runFit("help"); code != 0 || !strings.Contains(stdout, "validate") {
		t.Fatalf("help: %d %q", code, stdout)
	}
	if code, _, stderr := runFit("bogus"); code != 2 || !strings.Contains(stderr, `unknown command "bogus"`) {
		t.Fatalf("bogus: %d %q", code, stderr)
	}
}

func TestVersion(t *testing.T) {
	code, stdout, _ := runFit("version")
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if code != 0 || len(lines) != 3 || !strings.HasPrefix(lines[0], "fit ") || !strings.HasPrefix(lines[1], "fib ") || !strings.HasPrefix(lines[2], "go") {
		t.Fatalf("version: %d %q", code, stdout)
	}
	// The fib linked in is the one go.mod requires.
	if lines[1] == "fib unknown" {
		t.Fatalf("fib's version is unknown: %q", stdout)
	}
}

func TestValidate(t *testing.T) {
	for _, example := range []string{"testdata/hello.json", "testdata/proxy.json"} {
		if code, stdout, stderr := runFit("validate", "-c", example); code != 0 || stdout != example+": valid\n" {
			t.Fatalf("%s: %d %q %q", example, code, stdout, stderr)
		}
	}

	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	doc := `{"listeners": [],
"routes": [{"handler": {"module": "respond", "params": {"status": 101}}}]}`
	if err := os.WriteFile(bad, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runFit("validate", "-c", bad)
	if want := bad + ": listeners: at least one listener is needed, or a route or host whose name HTTPS by default can certify\n"; code != 1 || stderr != want {
		t.Fatalf("bad config: %d %q, want %q", code, stderr, want)
	}

	doc = `{"listeners": [{"name": "web", "address": ":0"}],
"routes": [{"handler": {"module": "respond", "params": {"status": 101}}}]}`
	if err := os.WriteFile(bad, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = runFit("validate", "-c", bad)
	if want := bad + ":2:67: routes[0].handler.params.status: 101 is an informational status, which cannot be a final response\n"; code != 1 || stderr != want {
		t.Fatalf("bad module params: %d %q, want %q", code, stderr, want)
	}

	// A config whose certificates come from ACME is valid without obtaining
	// them.
	acme := filepath.Join(dir, "acme.json")
	doc = `{"listeners": [{"name": "web", "address": ":0", "tls": {"acme": ["example.com"]}}],
"routes": [{"handler": {"module": "respond"}}]}`
	if err := os.WriteFile(acme, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := runFit("validate", "-c", acme); code != 0 || stdout != acme+": valid\n" {
		t.Fatalf("acme: %d %q %q", code, stdout, stderr)
	}

	// A config that writes no listeners, but a host name, is valid: HTTPS
	// by default makes its listeners.
	auto := filepath.Join(dir, "auto.json")
	if err := os.WriteFile(auto, []byte(`{"routes": [{"match": {"host": ["a.example"]}, "handler": {"module": "respond"}}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := runFit("validate", "-c", auto); code != 0 || stdout != auto+": valid\n" {
		t.Fatalf("auto: %d %q %q", code, stdout, stderr)
	}

	// A renamed field still loads, with a warning at its position.
	old := filepath.Join(dir, "old.json")
	doc = `{"listeners": [{"name": "web", "address": ":0"}],
"routes": [{"middleware": [{"module": "compress", "params": {"min_length": 512}}], "handler": {"module": "respond"}}]}`
	if err := os.WriteFile(old, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runFit("validate", "-c", old)
	if want := old + `:2:62: routes[0].middleware[0].params.min_length: deprecated: renamed "min_bytes", which takes the same value; the old name goes in config version 2` + "\n"; code != 0 || stdout != old+": valid\n" || stderr != want {
		t.Fatalf("renamed: %d %q %q, want %q", code, stdout, stderr, want)
	}

	if code, _, stderr := runFit("validate", "-c", filepath.Join(dir, "missing.json")); code != 1 || !strings.Contains(stderr, "missing.json") {
		t.Fatalf("missing file: %d %q", code, stderr)
	}
	if code, _, _ := runFit("validate", "extra"); code != 2 {
		t.Fatalf("extra argument: %d", code)
	}
}

func TestSchema(t *testing.T) {
	code, stdout, _ := runFit("schema")
	var s map[string]any
	if code != 0 || json.Unmarshal([]byte(stdout), &s) != nil || s["title"] != "fit config, schema version 1" {
		t.Fatalf("schema: %d %.200q", code, stdout)
	}
	if code, stdout, _ := runFit("schema", "-reference"); code != 0 || !strings.HasPrefix(stdout, "# Config reference\n") {
		t.Fatalf("schema -reference: %d %.200q", code, stdout)
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "fit.json")
	doc := `{"listeners": [{"name": "web", "address": "127.0.0.1:0", "protocols": ["http/1.1", "h2c"]}],
"routes": [{"handler": {"module": "respond"}}]}`
	if err := os.WriteFile(cfg, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	// A context already done: fit starts, then shuts down at once.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, errOut bytes.Buffer
	stopped := false
	code := serve(ctx, func() { stopped = true }, nil, []string{"-c", cfg}, &out, &errOut)
	lines := strings.Split(strings.TrimSpace(plain(out.String())), "\n")
	if code != 0 || len(lines) != 5 || !strings.HasPrefix(lines[0], `fit: listener "web" on 127.0.0.1:`) ||
		!strings.HasSuffix(lines[0], "(http/1.1, h2c)") ||
		!strings.HasPrefix(lines[1], "fit: config listeners=1 limits{") ||
		!strings.HasPrefix(lines[2], "fit: upstream engine{") ||
		lines[3] != "fit: shutting down" || lines[4] != "fit: stopped" || !stopped {
		t.Fatalf("run: %d %q %q", code, out.String(), errOut.String())
	}
	for _, line := range lines[1:3] {
		for _, want := range []string{"writeWatermark=", "maxPendingBytes=", "maxWriteQueueBytes=", "readBuffer="} {
			if !strings.Contains(line, want) {
				t.Errorf("startup line %.200q is missing %q", line, want)
			}
		}
	}

	if code, _, stderr := runFit("run", "-c", filepath.Join(dir, "missing.json")); code != 1 || !strings.HasPrefix(stderr, "fit run: stat ") {
		t.Fatalf("missing file: %d %q", code, stderr)
	}
	if err := os.WriteFile(cfg, []byte(`{"listeners": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runFit("run", "-c", cfg); code != 1 || stderr != cfg+": listeners: at least one listener is needed, or a route or host whose name HTTPS by default can certify\n" {
		t.Fatalf("bad config: %d %q", code, stderr)
	}
	if code, _, _ := runFit("run", "extra"); code != 2 {
		t.Fatalf("extra argument: %d", code)
	}
}

// TestValidateMediaAuthSecretFile checks that fit validate reads a media_auth
// policy's secret_file even when only a streaming listener names the policy,
// as applying the config does.
func TestValidateMediaAuthSecretFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "media.json")
	secret := filepath.Join(dir, "secret")
	doc := func() string {
		s, _ := json.Marshal(secret)
		return `{"listeners": [{"name": "web", "address": "127.0.0.1:0"}],
"media_auth": [{"name": "live", "secret_file": ` + string(s) + `}],
"streaming": {"rtmp": {"listen": "127.0.0.1:0", "auth": "live"}}}`
	}
	if err := os.WriteFile(path, []byte(doc()), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runFit("validate", "-c", path); code != 1 || !strings.Contains(stderr, `media_auth "live": secret_file`) {
		t.Fatalf("a missing secret_file: %d %q", code, stderr)
	}
	if err := os.WriteFile(secret, []byte("0123456789abcdef0123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := runFit("validate", "-c", path); code != 0 || stdout != path+": valid\n" {
		t.Fatalf("with the file: %d %q %q", code, stdout, stderr)
	}
}
