package workbench

import (
	"encoding/json"
	"io/fs"
	"os"
	pathpkg "path"
	"regexp"
	"strings"
	"testing"
)

// The page loads every script and style of the bundle, and nothing the
// bundle lacks.
func TestPages(t *testing.T) {
	p := Pages()
	index, err := fs.ReadFile(p, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	loaded := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?:src|href)="([^"]+)"`).FindAllStringSubmatch(string(index), -1) {
		ref := m[1]
		if strings.HasPrefix(ref, "data:") {
			continue
		}
		if _, err := fs.Stat(p, ref); err != nil {
			t.Errorf("index.html loads %s: %v", ref, err)
		}
		loaded[ref] = true
	}
	// The vendored files are loaded by a page when it needs them, as
	// gateway/media.js loads vendor/hls.min.js for a player: each script
	// is named by a script of the bundle, and comes with its license.
	var scripts strings.Builder
	if err := fs.WalkDir(p, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".js") && !strings.HasPrefix(path, "vendor/") {
			b, err := fs.ReadFile(p, path)
			scripts.Write(b)
			return err
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := fs.WalkDir(p, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path == "index.html" {
			return err
		}
		if strings.HasPrefix(path, "vendor/") {
			if js, ok := strings.CutSuffix(path, ".min.js"); ok {
				if !strings.Contains(scripts.String(), "'"+path+"'") {
					t.Errorf("%s is loaded by no script of the bundle", path)
				}
				if _, err := fs.Stat(p, js+".LICENSE.txt"); err != nil {
					t.Errorf("%s comes without its license: %v", path, err)
				}
			}
			return nil
		}
		if strings.HasPrefix(path, "legacy/") {
			return nil // the legacy bundle's own index.html loads it (TestLegacyPages)
		}
		if !loaded[path] {
			t.Errorf("%s is not loaded by index.html", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The core comes first: the library in the head, then the workbench,
	// then the modules that register with it.
	s := string(index)
	ui, wb := strings.Index(s, `src="core/ui.js"`), strings.Index(s, `src="core/workbench.js"`)
	if ui < 0 || wb < ui {
		t.Fatal("core/ui.js and core/workbench.js are not loaded first")
	}
	for ref := range loaded {
		if strings.HasSuffix(ref, ".js") && !strings.HasPrefix(ref, "core/") && strings.Index(s, `src="`+ref+`"`) < wb {
			t.Errorf("%s is loaded before core/workbench.js", ref)
		}
	}
}

// HLSJS is hls.js, vendored once for every page that plays HLS.
// TestLegacyPages checks the deprecated workbench kept at /legacy/: its
// index.html loads every file of its own, and what it shares with the
// current pages (the schema's Chinese) is there.
func TestLegacyPages(t *testing.T) {
	p := Pages()
	index, err := fs.ReadFile(p, "legacy/index.html")
	if err != nil {
		t.Fatal(err)
	}
	loaded := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?:src|href)="([^"]+)"`).FindAllStringSubmatch(string(index), -1) {
		ref := m[1]
		if strings.HasPrefix(ref, "data:") || ref == "../" {
			continue
		}
		full := pathpkg.Clean("legacy/" + ref)
		if _, err := fs.Stat(p, full); err != nil {
			t.Errorf("legacy/index.html loads %s: %v", ref, err)
		}
		loaded[full] = true
	}
	if err := fs.WalkDir(p, "legacy", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path == "legacy/index.html" {
			return err
		}
		if !loaded[path] {
			t.Errorf("%s is not loaded by legacy/index.html", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestHLSJS(t *testing.T) {
	js, license := HLSJS()
	if len(js) < 100<<10 || !strings.Contains(string(license), "Apache License") {
		t.Fatalf("hls.js: %d bytes, license %q", len(js), license)
	}
}

// gateway/schema-zh.js holds the Chinese of every description of the
// config's schema, schema/fit.schema.json, and nothing else; config.js
// words the renamed fields' own.
func TestSchemaZh(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "gateway/schema-zh.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	start, end := strings.Index(s, "window.FitSchemaZh = "), strings.LastIndex(s, ";")
	if start < 0 || end < start {
		t.Fatal("gateway/schema-zh.js does not set window.FitSchemaZh")
	}
	var zh map[string]string
	if err := json.Unmarshal([]byte(s[start+len("window.FitSchemaZh = "):end]), &zh); err != nil {
		t.Fatalf("gateway/schema-zh.js: %v", err)
	}
	raw, err := os.ReadFile("../../schema/fit.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	docs := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if d, ok := v["description"].(string); ok && v["deprecated"] != true {
				docs[d] = true
			}
			for _, x := range v {
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(schema)
	for d := range docs {
		if zh[d] == "" {
			t.Errorf("gateway/schema-zh.js lacks %q", d)
		}
	}
	for d := range zh {
		if !docs[d] {
			t.Errorf("gateway/schema-zh.js holds %q, which the schema no longer has", d)
		}
	}
	if got := SchemaZh(); len(got) != len(zh) || got["A console user's name."] != zh["A console user's name."] {
		t.Errorf("SchemaZh has %d descriptions, the file %d", len(got), len(zh))
	}
}

// TestMenuOrder keeps the workbench menu's order and its collapsed-by-default
// nodes: the overview in its own Workbench section, then the Engine section
// with the ports, the listeners, the hosts and every feature module (ending
// with WebDav, BitTorrent and sync), no Roles or Data section, and a module
// opened only by a click.
func TestMenuOrder(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "core/workbench.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	// RANK, the modules the menu names first, in order.
	start := strings.Index(s, "var RANK = [")
	if start < 0 {
		t.Fatal("core/workbench.js has no RANK")
	}
	end := strings.Index(s[start:], "];")
	if end < 0 {
		t.Fatal("core/workbench.js's RANK has no end")
	}
	var rank []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(s[start:start+end], -1) {
		rank = append(rank, m[1])
	}
	at := func(id string) int {
		for i, x := range rank {
			if x == id {
				return i
			}
		}
		return -1
	}
	// The gateway's pages come first, in the order 概览, 引擎, 监听, then hosts.
	gw := []string{"gw.overview", "engine", "gw.listeners", "hosts"}
	for i, id := range gw {
		if got := at(id); got != i {
			t.Errorf("RANK[%d] is %q, want %q", got, id, gw[i])
		}
	}
	// The Engine section ends with WebDav, BitTorrent and sync: the last two
	// are not named in RANK but sort by their order after the one WebDav gets.
	for _, id := range []string{"gw.webdav", "bittorrent", "sync"} {
		if at(id) >= 0 {
			t.Errorf("RANK names %s: it must sort at the end of Features", id)
		}
	}
	// Two sections hold it all: Workbench (the overview) and Engine (the
	// engine's own entries and every feature and role); no Roles, Data or
	// separate Features section is left, and the engine item is named Ports.
	for _, sec := range []string{"sec.roles", "sec.data", "sec.features", "sec.gateway"} {
		if strings.Contains(s, "'"+sec+"'") {
			t.Errorf("core/workbench.js still has the %s section", sec)
		}
	}
	for _, sec := range []string{"sec.workbench", "sec.engine"} {
		if !strings.Contains(s, "'"+sec+"'") {
			t.Errorf("core/workbench.js lacks the %s section", sec)
		}
	}
	if !strings.Contains(s, "'engine': 'wb.ports'") {
		t.Error("core/workbench.js does not name the engine item Ports under the Engine section")
	}
	if !strings.Contains(s, "return 1; // the Engine's") {
		t.Error("core/workbench.js does not sort an unlisted module into the Engine section")
	}
	// A module's node and a port's node are collapsed unless localStorage says
	// an open one, and visiting a page never opens its module.
	if !strings.Contains(s, "'m:' + m.id, isOpen = open[mkey] === true") {
		t.Error("core/workbench.js opens a module's node by default")
	}
	if strings.Contains(s, "setOpen(mk, true") {
		t.Error("core/workbench.js opens the module shown from its page")
	}
}

// TestConfigClientScope checks that no script initializes the shared config client with the global UI when it loads:
// FitConfig.with keeps the first UI it is given, so a top-level FitConfig.with(UI) would make every page ask
// /api/schema and /api/config of the console root, where they are 404 since the modules are under /api/m/<module>/.
func TestConfigClientScope(t *testing.T) {
	p := Pages()
	err := fs.WalkDir(p, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".js") ||
			strings.HasPrefix(path, "legacy/") || strings.HasPrefix(path, "vendor/") {
			return err
		}
		b, err := fs.ReadFile(p, path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "FitConfig.with(UI)") || strings.HasPrefix(line, "  FitConfig.with(UI)") {
				t.Errorf("%s:%d initializes the config client with the global UI, not a module's scoped one", path, i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
