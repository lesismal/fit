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
// nodes: the Runtime section's overview, then the Feature config section with
// Listeners and Hosts first, ending with WebDav, BitTorrent and sync; a role is
// no entry of its own but hangs under the feature config that runs it; no
// Engine, Roles or Data section; and a module opened only by a click.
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
	// The Runtime section's overview, then the Feature config section's first two
	// pages: the listeners and the hosts. / 先“运行时”的概览，再“功能配置”的前两页：监听与 Host。
	gw := []string{"gw.overview", "gw.listeners", "hosts"}
	for i, id := range gw {
		if got := at(id); got != i {
			t.Errorf("RANK[%d] is %q, want %q", got, id, gw[i])
		}
	}
	if at("engine") >= 0 {
		t.Error("RANK names engine: the ports are in the Listeners module now")
	}
	// The Features section ends with WebDav, BitTorrent and sync: the last two
	// are not named in RANK but sort by their order after the one WebDav gets.
	for _, id := range []string{"gw.webdav", "bittorrent", "sync"} {
		if at(id) >= 0 {
			t.Errorf("RANK names %s: it must sort at the end of Features", id)
		}
	}
	// Gateway and Features, as before: no Engine, Roles or Data section.
	for _, sec := range []string{"sec.roles", "sec.data", "sec.engine", "sec.workbench"} {
		if strings.Contains(s, "'"+sec+"'") {
			t.Errorf("core/workbench.js still has the %s section", sec)
		}
	}
	for _, sec := range []string{"sec.gateway", "sec.features"} {
		if !strings.Contains(s, "'"+sec+"'") {
			t.Errorf("core/workbench.js lacks the %s section", sec)
		}
	}
	// Runtime and Feature config, as the headings say. / 小标题为“运行时”与“功能配置”。
	for _, want := range []string{"'sec.gateway': 'Runtime'", "'sec.gateway': '运行时'", "'sec.features': 'Feature config'", "'sec.features': '功能配置'"} {
		if !strings.Contains(s, want) {
			t.Errorf("core/workbench.js does not word a section as %q", want)
		}
	}
	// The listeners and the hosts are Feature config's, not the Runtime section's.
	// 监听与 Host 属于“功能配置”，不属于“运行时”。
	if !strings.Contains(s, "['sec.gateway', ['gw.overview']]") {
		t.Error("core/workbench.js keeps more than the overview in the Runtime section")
	}
	// A module with under is no menu entry of its own: it hangs under the feature config that runs it.
	// 带 under 的模块不单独成为菜单项，挂在运行它的功能配置下。
	for _, want := range []string{"if (m.def.under) return;", "function underOf(id)", "function underNode(c)"} {
		if !strings.Contains(s, want) {
			t.Errorf("core/workbench.js does not nest a feature config's roles: lacks %q", want)
		}
	}
	for id, under := range map[string]string{"tunnel.hub": "gw.tunnel", "tunnel.node": "gw.tunnel",
		"tunnel.proxy": "gw.tunnel", "llm.hub": "gw.llm", "llm.node": "gw.llm", "llm.proxy": "gw.llm"} {
		file := "tunnel/" + strings.Split(id, ".")[1] + ".js"
		if strings.HasPrefix(id, "llm.") {
			file = "llm/" + strings.Split(id, ".")[1] + ".js"
		}
		b, err := fs.ReadFile(Pages(), file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "under: '"+under+"'") {
			t.Errorf("%s (%s) is not under %s", file, id, under)
		}
	}
	if !strings.Contains(s, "return 3; // the Features'") {
		t.Error("core/workbench.js does not sort an unlisted module into the Features section")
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

// TestWordsDefined fails when a page asks for a word no script defines: a t('u.add') without its ['u.add', ...]
// entry shows the key itself, as the Upstreams page's Add button did. The keys a page builds from a prefix and a
// suffix end with "." and are left out. The check is over the whole bundle, so a word defined in one script counts
// for another; a word a module registers only for itself is still the module's own business.
func TestWordsDefined(t *testing.T) {
	p := Pages()
	defined := map[string]bool{}
	used := map[string]bool{}
	err := fs.WalkDir(p, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".js") ||
			strings.HasPrefix(path, "legacy/") || strings.HasPrefix(path, "vendor/") {
			return err
		}
		b, err := fs.ReadFile(p, path)
		if err != nil {
			return err
		}
		s := string(b)
		for _, m := range regexp.MustCompile(`\[\s*'([A-Za-z0-9_@./-]+)'\s*,\s*'`).FindAllStringSubmatch(s, -1) {
			defined[m[1]] = true
		}
		for _, m := range regexp.MustCompile(`'([A-Za-z0-9_@./-]+)'\s*:\s*'`).FindAllStringSubmatch(s, -1) {
			defined[m[1]] = true
		}
		for _, m := range regexp.MustCompile(`\b(?:t|t2|tt|UI\.t|ui\.t|FC\.t)\(\s*['"]([A-Za-z0-9_@./-]+)['"]`).FindAllStringSubmatch(s, -1) {
			used[m[1]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for key := range used {
		if !defined[key] && !strings.HasSuffix(key, ".") {
			t.Errorf("the bundle uses the word %q but no script defines it", key)
		}
	}
}

// TestShellStatusScoped keeps the shell's version badge on the admin module's /status: the console's root serves no
// /api/status, so asking for it there answers 404 in every page's console. A console without the admin module shows
// no version instead.
func TestShellStatusScoped(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "core/workbench.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	if strings.Contains(s, "UI.api('GET', '/api/status')") {
		t.Error("core/workbench.js asks the console root for /api/status, which 404s")
	}
	if !strings.Contains(s, "UI.scope('admin').api('GET', '/api/status')") {
		t.Error("core/workbench.js does not read the version through the admin module")
	}
}

// TestFeatureOverview keeps the configured things in one list, the same rows on every feature config's Overview page
// and on the Runtime Overview: each with its state, and the page that edits it. It also keeps the cache's general
// parameters, which the member `cache` sets for every zone.
func TestFeatureOverview(t *testing.T) {
	index, err := fs.ReadFile(Pages(), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	at := func(ref string) int { return strings.Index(string(index), ref) }
	if at(`src="gateway/featureoverview.js"`) < 0 {
		t.Fatal("index.html does not load gateway/featureoverview.js")
	}
	if at(`src="gateway/featureoverview.js"`) < at(`src="gateway/config.js"`) || at(`src="gateway/featureoverview.js"`) > at(`src="gateway/overview.js"`) {
		t.Error("gateway/featureoverview.js is not loaded after config.js and before the pages that use it")
	}
	b, err := fs.ReadFile(Pages(), "gateway/featureoverview.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	// Every feature config module, in the menu's order. / 功能配置的每个模块，按菜单顺序。
	for _, id := range []string{"'gw.listeners'", "'hosts'", "'gw.reverse'", "'gw.forward'", "'gw.l4'", "'gw.tls'", "'gw.cache'",
		"'gw.streaming'", "'gw.mediaauth'", "'gw.medialib'", "'gw.webrtc'", "'gw.tunnel'", "'gw.llm'", "'gw.webdav'", "'bittorrent'", "'sync'"} {
		if !strings.Contains(src, id) {
			t.Errorf("gateway/featureoverview.js has no rows for %s", id)
		}
	}
	for _, want := range []string{"function rows(cfg, t, st, ids)", "function table(UI, t, list, opts)", "'fo.on'", "'fo.off'", "'fo.unset'"} {
		if !strings.Contains(src, want) {
			t.Errorf("gateway/featureoverview.js lacks %q", want)
		}
	}
	// Every feature config's page is an Overview first. / 每个功能配置都以概览页开头。
	for _, file := range []string{"gateway/modules.js", "gateway/features.js", "gateway/hosts.js", "gateway/media.js",
		"gateway/webdav.js", "bittorrent/bittorrent.js", "sync/sync.js"} {
		b, err := fs.ReadFile(Pages(), file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "FitFeatureOverview.nav()") || !strings.Contains(string(b), "FitFeatureOverview.render(") {
			t.Errorf("%s does not draw its Overview from gateway/featureoverview.js", file)
		}
	}
	// The Runtime Overview lists the same rows, and the cache page edits the general parameters.
	// 运行时概览列出同样的行；缓存页编辑通用参数。
	b, err = fs.ReadFile(Pages(), "gateway/overview.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "FitFeatureOverview.table(UI, t, FitFeatureOverview.rows(cfg, t, st)") {
		t.Error("gateway/overview.js does not list the configured things")
	}
	b, err = fs.ReadFile(Pages(), "gateway/modules.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"id: 'general'", "function general()", "FitConfig.with(UI).section('cache'", "cache: 1,"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("gateway/modules.js's cache page lacks %q", want)
		}
	}
}

// TestListenerSelection keeps each port config, port feature and role listener on a link of its own: while they shared
// a page's href, every sibling row was marked and the page showed every port or every role. The page then shows the
// part the link names, and a page's own menu item is marked only when the hash is its href exactly.
func TestListenerSelection(t *testing.T) {
	checks := []struct{ file, want string }{
		{"gateway/engine.js", "'#/gw.listeners/listeners?port=' + encodeURIComponent(port.name)"},
		{"gateway/listeners.js", "function link(page, part, address)"},
		{"gateway/listeners.js", "?part=' + encodeURIComponent(part) + '&addr='"},
		{"gateway/features.js", "C.subsection(def.member + '.' + part)"},
		{"gateway/features.js", "C.stateBar(def.roles, { part: part })"},
		{"bittorrent/bittorrent.js", "C.subsection('bittorrent.' + part)"},
		{"bittorrent/bittorrent.js", "C.stateBar(['bittorrent.client', 'bittorrent.tracker']"},
		{"gateway/engine.js", "function togglePort(name, on)"},
		{"gateway/engine.js", "t2('e.table.state')"},
		{"gateway/config.js", "function stateBar(roles, opts)"},
		// The Overview first, then the ports, then the roles' listeners. / 先概览，再各端口，最后各角色的监听。
		{"gateway/engine.js", "nav: function () { return [{ id: 'listeners', icon: 'dashboard', label: t('e.config') }].concat(ports(), roleNav()); }"},
		{"gateway/engine.js", "['e.config', 'Overview', '概览']"},
		// Every port's feature link names the port, and a page that lists routes narrows them to it.
		// 端口下每项功能的链接都带该端口，列出路由的页面据此限定。
		{"gateway/engine.js", "function portHref(href, port)"},
		{"gateway/engine.js", "href: portHref(href, port)"},
		{"gateway/config.js", "function pagePort()"},
		{"gateway/config.js", "function servesPort(x, port)"},
		{"gateway/config.js", "pagePort: pagePort, servesPort: servesPort"},
		// The menu item of a page is marked only when the hash is its href, not when a query narrows the same page.
		// 页面的菜单项仅在哈希与它的 href 一致时标记，同一页上的查询不算。
		{"core/workbench.js", "function atHash(a)"},
		// Automatic HTTPS shows only the port's part of the member. / 自动 HTTPS 只显示该端口的那部分。
		{"gateway/modules.js", "port === 'http' ? ['http_port', 'disable_redirects'] : port === 'https' ? ['https_port', 'disable'] : null"},
	}
	for _, c := range checks {
		b, err := fs.ReadFile(Pages(), c.file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), c.want) {
			t.Errorf("%s does not keep %q", c.file, c.want)
		}
	}
}
