package workbench

import (
	"encoding/json"
	"io/fs"
	"os"
	pathpkg "path"
	"regexp"
	"strings"
	"testing"

	"github.com/lesismal/fit/config"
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
	// The Overview section's Runtime page and General config, then the Feature config
	// section's first two pages: the listeners and the hosts. / 先“概览”分组的运行时与通用配置，
	// 再“功能配置”的前两页：监听与 Host。
	gw := []string{"gw.overview", "sys.config", "gw.listeners", "hosts"}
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
	// Overview and Feature config, as the headings say: the Runtime page and General config sit under Overview.
	// 小标题为“概览”与“功能配置”：运行时与通用配置在“概览”下。
	for _, want := range []string{"'sec.gateway': 'Overview'", "'sec.gateway': '概览'", "'sec.features': 'Feature config'", "'sec.features': '功能配置'"} {
		if !strings.Contains(s, want) {
			t.Errorf("core/workbench.js does not word a section as %q", want)
		}
	}
	if !strings.Contains(s, "['sec.gateway', ['gw.overview', 'sys.config']]") {
		t.Error("core/workbench.js does not keep the Runtime page and General config under Overview")
	}
	if strings.Contains(s, "'sec.config'") {
		t.Error("core/workbench.js still has the Configuration section")
	}
	// The JSON, Consistency, Config history and Logs pages are links of General config, their modules hidden.
	// JSON、一致性检查、配置历史与日志是通用配置的链接，其模块为 hidden。
	for _, want := range []string{"if (parentOf(m) || m.def.hidden) return;", "function hitNodes(a)",
		"m.def.under === id", "nodes2[n.getAttribute('data-key')]"} {
		if !strings.Contains(s, want) {
			t.Errorf("core/workbench.js does not hide a module whose pages another links: lacks %q", want)
		}
	}
	for _, file := range []string{"gateway/modules.js", "gateway/check.js", "gateway/logs.js"} {
		b, err := fs.ReadFile(Pages(), file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "hidden: true") {
			t.Errorf("%s registers no hidden module", file)
		}
	}
	// A module with under hangs under the feature config that runs it, but only where that config is served: a role's
	// own console serves the role alone, and the role must then be an entry of its own, with its pages, or the pages
	// have no way in at all.
	// 带 under 的模块挂在运行它的功能配置下，但仅限本控制台提供该功能配置时：角色自己的控制台只提供该角色，此时角色必须
	// 自身成为菜单项（页面在其下），否则那些页面完全无从进入。
	for _, want := range []string{"if (parentOf(m) || m.def.hidden) return;", "function parentOf(m)",
		"var p = m.def.under && byId[m.def.under]", "parentOf(m) ? underOf(m.id) : []",
		"!parentOf(m) && !m.def.hidden", "function underOf(id)", "function underNode(c)"} {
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
	if !strings.Contains(s, "return FEATURE_SECTION;") || !strings.Contains(s, "var FEATURE_SECTION = (function () {") {
		t.Error("core/workbench.js does not sort an unlisted module into the Feature config section")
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

// TestRoleConsoleMenu: a role's own console serves the role's module alone, without the feature config module the role
// hangs under (under: 'gw.llm' or 'gw.tunnel'). The menu must then draw the role as an entry of its own; skipping every
// module with under leaves the role console with no menu at all, which is how the LLM node's console lost its Models,
// GPUs and Actions pages.
// 角色自己的控制台只提供该角色模块，没有其 under 指向的功能配置模块；此时菜单必须把角色画成独立条目。跳过所有带 under
// 的模块会让角色控制台完全没有菜单——LLM 节点控制台就是这样丢掉了模型、显卡与操作页面的入口。
func TestRoleConsoleMenu(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "core/workbench.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	// parentOf names the module to hang under only when this console serves it; the tree, the menu list and a module's
	// entry all consult it, so a role with no feature config module is an entry with its own pages.
	for _, want := range []string{
		"function parentOf(m)",
		"var p = m.def.under && byId[m.def.under];",
		"return p && !p.def.hidden ? p : null;",
		"if (parentOf(m) || m.def.hidden) return;",
		"parentOf(m) ? underOf(m.id) : []",
		"!parentOf(m) && !m.def.hidden",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("core/workbench.js lacks %q: a role's own console would show no menu", want)
		}
	}
	if strings.Contains(s, "if (m.def.under || m.def.hidden) return;") {
		t.Error("core/workbench.js still skips every module with under, even where its feature config is not served")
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

// TestManagerAssistant keeps the manager's assistant while a member's pages are shown: the member serves none, so the
// shell asks the manager's own workbench and mounts the ai module's panel, its Ask AI button and its menu entry against
// the manager's ai module (/api/m/ai), not the member's.
func TestManagerAssistant(t *testing.T) {
	checks := []struct{ file, want string }{
		{"core/workbench.js", "function managerWork()"},
		{"core/workbench.js", "return UI.api('GET', '/api/workbench').catch(function () { return null; });"},
		{"core/workbench.js", "function withManager(wb, mgr)"},
		{"core/workbench.js", "if (member && !served['ai'] && wb.manager && (wb.manager.modules || []).indexOf('ai') >= 0)"},
		{"core/workbench.js", "function mountManagerAssistant(root, side, extra, assistant)"},
		{"core/workbench.js", "var aiUI = UI.own('ai', 'ai');"},
		{"core/workbench.js", "var ask = d.topbar(aiUI, root);"},
		{"core/workbench.js", "tools.insertBefore(entry, tools.querySelector('.tree__search') || tools.firstChild);"},
		{"core/ui.js", "function own(server, ns) {"},
		{"core/ui.js", "o.base = '/api/m/' + encodeURIComponent(server);"},
		{"core/ui.js", "scope: scope, own: own,"},
		{"core/ui.js", "o.member = false;"},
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

// TestGeneralConfigMenu keeps the Overview section's two entries — the Runtime page and General config — and General
// config's pages in the order asked: the listeners' JSON, Consistency and Config history below the config's sources,
// then Import / Export and the other members, then Logs. Those pages belong to hidden modules, linked from here.
func TestGeneralConfigMenu(t *testing.T) {
	b, err := fs.ReadFile(Pages(), "gateway/modules.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		"['m.config', 'General config', '通用配置']",
		"var LINKS = [",
		"{ label: 'm.json', href: '#/sys.json/json', icon: 'code' }",
		"{ label: 'm.check', href: '#/sys.check/check', icon: 'check' }",
		"{ label: 'm.versions', href: '#/sys.versions/versions', icon: 'history' }",
		"{ id: 'transfer', icon: 'swap', label: 'cf.ie.page' }",
		"{ id: 'other', icon: 'cube', label: 's.other' }",
		"{ label: 'm.logs', href: '#/sys.logs/logs', icon: 'log' }",
		"nav: SYS.map(function (s) { return { id: s, icon: SYS_ICONS[s], label: 's.' + s }; }).concat(LINKS),",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("gateway/modules.js lacks %q", want)
		}
	}
	// The order asked, inside LINKS: JSON, Consistency, Config history, Import / Export, the other members, Logs.
	start := strings.Index(s, "var LINKS = [")
	if start < 0 {
		t.Fatal("gateway/modules.js has no LINKS")
	}
	end := strings.Index(s[start:], "];")
	if end < 0 {
		t.Fatal("gateway/modules.js's LINKS has no end")
	}
	links := s[start : start+end]
	at := func(x string) int { return strings.Index(links, x) }
	order := []string{"'#/sys.json/json'", "'#/sys.check/check'", "'#/sys.versions/versions'", "'cf.ie.page'", "'s.other'", "'#/sys.logs/logs'"}
	for i := 1; i < len(order); i++ {
		if at(order[i-1]) < 0 || at(order[i]) < 0 || at(order[i-1]) > at(order[i]) {
			t.Errorf("General config's pages are out of order: %q before %q", order[i-1], order[i])
		}
	}
	// The Runtime page, under Overview. / 运行时页面，位于“概览”分组。
	b, err = fs.ReadFile(Pages(), "gateway/overview.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "['mod.label', 'Runtime', '运行时']") {
		t.Error("gateway/overview.js names its page something other than Runtime")
	}
	b, err = fs.ReadFile(Pages(), "core/workbench.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"'wb.global': 'General config'", "'wb.global': '通用配置'"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("core/workbench.js lacks %q", want)
		}
	}
}

// TestCertificateManagement keeps the certificates page's display and its regular operations: what the running
// config serves with its source and details, the configured certificates grouped by who serves them, order, add, edit
// (moving included), delete, the on/off switch and a check of the files, all in the draft; and the API and config
// behind them.
func TestCertificateManagement(t *testing.T) {
	checks := []struct{ file, want string }{
		{"gateway/modules.js", "function certs()"},
		{"gateway/modules.js", "function summaryContent()"},
		{"gateway/modules.js", "function servedContent()"},
		{"gateway/modules.js", "function configuredContent()"},
		{"gateway/modules.js", "function groupCard(g)"},
		{"gateway/modules.js", "function add(owner)"},
		{"gateway/modules.js", "function editCert(r)"},
		{"gateway/modules.js", "function del(r)"},
		{"gateway/modules.js", "function certForm(owner, row)"},
		{"gateway/modules.js", "r.cc.disabled = !on"},
		{"gateway/modules.js", "C.draft.certificates.push({ cert_file: v.cert_file, key_file: v.key_file })"},
		{"gateway/modules.js", "l.tls.certificates.push({ cert_file: v.cert_file, key_file: v.key_file })"},
		{"gateway/modules.js", "['c.source.file.all', 'All TLS listeners', '全部 TLS 监听']"},
		// The order is editable, and a move swaps the two entries in the draft. / 顺序可编辑，上移/下移交换草稿中的两项。
		{"gateway/modules.js", "function move(r, dir)"},
		{"gateway/modules.js", "arr[r.ci] = arr[j]"},
		// What is served says where it comes from, and whether a configured certificate serves now. / 所服务的证书说出处，
		// 已配置的证书说出是否正在提供。
		{"gateway/modules.js", "function sourceCell(c)"},
		{"gateway/modules.js", "function statusCell(r)"},
		{"gateway/modules.js", "function detailsCert(c)"},
		{"gateway/modules.js", "function configuredDetails(r)"},
		{"gateway/modules.js", "function configuredAsk(r)"},
		{"gateway/modules.js", "function servedBy(fp)"},
		{"gateway/modules.js", "function autoListeners()"},
		{"gateway/modules.js", "function autoTLSListeners()"},
		{"gateway/modules.js", "function generatedCard()"},
		{"gateway/modules.js", "function tlsCapable()"},
		{"gateway/modules.js", "['c.gen.title', 'Generated by automatic HTTPS'"},
		{"gateway/modules.js", "l.acme || []"},
		// The files are checked before they are added, and the check is the Admin API's. / 添加前检查文件，检查走 Admin API。
		{"gateway/modules.js", "function loadInspect()"},
		{"gateway/modules.js", "function checkOne(cc)"},
		{"gateway/modules.js", "'/api/tls/inspect?'"},
		{"gateway/modules.js", "function duplicate(v)"},
		// The page's raw tabs cover both members it edits. / 页面的原始文本标签覆盖它编辑的两个成员。
		{"gateway/modules.js", "members: ['listeners', 'certificates']"},
		{"gateway/modules.js", "omit: ['certificates']"},
		{"gateway/config.js", "if (opts.omit && s.properties)"},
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
	for _, c := range []struct{ file, want string }{
		{"config/config.go", "Disabled bool"},
		{"config/config.go", "Certificates  []Certificate"},
		{"config/config.go", "func (t *TLS) HasCertificates() bool"},
		{"config/autohttps.go", "!t.HasCertificates()"},
		{"config/autohttps.go", "func (c *Config) HasCertificates() bool"},
		{"config/webrtc.go", "!t.TLS.HasCertificates()"},
		{"runtime/graph.go", "if staticTLS.HasCertificates() {"},
		{"runtime/graph.go", "merged.Certificates = append(append([]config.Certificate{}, t.Certificates...), c.Certificates...)"},
		{"tlsmgr/static.go", "if cc.Disabled {"},
		{"tlsmgr/static.go", "return nil, cc.At.Errorf(\"%v\", err)"},
		// What a configured pair says, and what a served certificate comes from. / 已配置文件对的内容，与所服务证书的来源。
		{"tlsmgr/inspect.go", "func Inspect(certFile, keyFile string) (Details, error)"},
		{"tlsmgr/inspect.go", "func Fingerprint(leaf *x509.Certificate) string"},
		{"admin/tlsinspect.go", "const maxInspectCerts = 100"},
		{"admin/tlsinspect.go", "func (s *Server) inspectCerts(w http.ResponseWriter, r *http.Request)"},
		{"admin/certsource.go", "func (cs *Configs) certSources(version uint64, cfg *config.Config) *certSourceIndex"},
		{"admin/status.go", "Fingerprint: tlsmgr.Fingerprint(c.Leaf)"},
		{"admin/status.go", "annotateListeners(st.Listeners, cfg)"},
		{"admin/server.go", "Auto bool `json:\"auto,omitempty\"`"},
	} {
		b, err := os.ReadFile("../../" + c.file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), c.want) {
			t.Errorf("%s does not keep %q", c.file, c.want)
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

// TestAssistantWriteSettings: the assistant's Settings page offers the
// write level, worded in both languages, and no switch to turn confirmation
// off: the levels it lists are the server's, so the page has only to word
// write.
func TestAssistantWriteSettings(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "ai/settings.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"['lv.write', 'write', '写入']",
		"write: also saves changes itself, after you confirm.",
		"write：另可保存修改，保存前一律由你确认。",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("ai/settings.js lacks %q", want)
		}
	}
	for _, gone := range []string{
		"Write without confirmation",
		"写入无需确认",
		"u.confirm_writes",
		"'confirm_writes'",
		"disabled = effective(u) !== 'write'",
	} {
		if strings.Contains(s, gone) {
			t.Errorf("ai/settings.js still has %q", gone)
		}
	}
}

// TestAssistantWriteAudit: the Audit log page shows a write's kind, tool and
// members, has a write filter, and words its outcomes in both languages.
func TestAssistantWriteAudit(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "ai/audit.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"['k.write', 'write', '写入']",
		"['au.write', 'Write', '写入']",
		"['au.members', 'members: {members}', '成员：{members}']",
		"['o.cancelled', 'cancelled, nothing changed', '已取消，未做改动']",
		"['o.expired', 'not saved, the config changed', '未保存，配置已变化']",
		"['write', t('k.write')]",
		"render: written",
		"e.members.join(', ')",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("ai/audit.js lacks %q", want)
		}
	}
}

// TestAssistantWriteConfirmPanel: the panel draws a write's confirm card —
// its tool, members, check, diff, and Apply and Cancel — calls the write's
// confirm and cancel endpoints with the revision and ETag it saw, handles a
// config that changed (412) or a write already decided (409), records the
// version a save made, and words it in both languages.
func TestAssistantWriteConfirmPanel(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "ai/panel.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"case 'confirm': T.write(ev.write); break;",
		"if (c.write) { if (!T) T = turn(); T.write(c.write); }",
		"if (why !== 'ask' && why !== 'confirm') T.retry();",
		"function writeCard(w) {",
		"function writeDiff(diff) {",
		"function decideWrite(w, action) {",
		"'/api/writes/' + encodeURIComponent(w.id) + '/' + action",
		"body.etag = w.base_etag || ''",
		"res.status === 412",
		"res.status !== 200",
		"reloadConversation();",
		"UI.icon('check'), t('p.writeApply')",
		"t('p.writeCancel')",
		"t('p.writeMembers'",
		"t('p.writeDiff')",
		"t('p.writeChecks')",
		"'p.writeSaved': 'Saved as config version {n}.'",
		"'p.writeApplied': '已保存为配置版本 {n}：{summary}'",
		"'tool.config_write': '配置写入'",
		"(name === 'config_write' || name === 'page_save') && !isErr",
		"t(name === 'page_save' ? 'p.pageSaved' : 'p.writeSaved', { n: saved.version })",
		"UI.tabs(formats.map(function (f) { return [f, '.' + f]; })",
		"'p.can.write': 'I can also save changes myself; every save asks you to confirm before it takes effect.'",
		"'p.can.write': '我还可以自行保存修改：每次保存前都会先请你确认，确认后才生效。'",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("ai/panel.js lacks %q", want)
		}
	}
	for _, gone := range []string{"unless you turned that off", "除非你关闭了确认", "confirmations off", "无需确认、直接保存"} {
		if strings.Contains(s, gone) {
			t.Errorf("ai/panel.js still says %q", gone)
		}
	}
}

// TestAssistantProposalApplyAndPageSave: the panel notes a page saved as a
// version, and the config page's own Save and apply backs page_save, always
// with the person's confirmation through its review dialog; it answers the
// version and warnings, or the page's errors.
func TestAssistantProposalApplyAndPageSave(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "ai/panel.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"'p.pageSaved': 'Saved the page as config version {n}.'",
		"'p.pageSaved': '已把页面保存为配置版本 {n}。'",
		"name === 'page_save'",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("ai/panel.js lacks %q", want)
		}
	}
	src, err = fs.ReadFile(Pages(), "gateway/config.js")
	if err != nil {
		t.Fatal(err)
	}
	s = string(src)
	for _, want := range []string{
		"function submit(dry) {",
		"return UI.reviewed({ what: t('cf.review.what'",
		"function aiSave() {",
		"submit(false)",
		"return { version: res.version, warnings: w };",
		"return { error: res.error || (r.status === 412 ? t('cf.changed')",
		"the person cancelled the save: nothing was saved",
		"the page has no unsaved changes to save",
		"return Promise.resolve({ error: t('cf.raw.bad') })",
		"return { error: t('cf.raw.blocked') }",
		"catch(function (e) { UI.fail(e); return { error: e && e.message ? e.message : String(e) }; })",
		"if (!res) return Promise.reject(new Error('the person cancelled the save: nothing was saved'));",
		"case 'page_save': return aiSave();",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("gateway/config.js lacks %q", want)
		}
	}
	for _, gone := range []string{"review === false", "args.confirm !== false"} {
		if strings.Contains(s, gone) {
			t.Errorf("gateway/config.js still has %q, a save that skips the review", gone)
		}
	}
}

// TestAssistantConfigWriteFunctions: the Functions page lists config_write
// with its words and level in both languages, and says that a write confirms.
func TestAssistantConfigWriteFunctions(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "ai/functions.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"['t.config_write', 'Saves a change to the config as one new version",
		"'把配置变更保存为一个新版本",
		"['t.proposal_apply', 'Applies the conversation",
		"'像面板的“应用”一样应用对话中待定的提案",
		"['t.page_save', 'Saves the draft the open page holds",
		"'通过页面自己的“保存并应用”保存当前页面的草稿",
		"['why.needs the level write', 'needs the level write', '需要 write 级别']",
		"config_write saves a checked change",
		"both wait for your confirmation in the panel before anything is saved or applied",
		"两者都会先在面板中请你确认，确认后才会保存或应用",
		"it always waits for your confirmation on the card before it saves",
		"保存前一律先在确认卡上请你确认，确认后保存并报告新版本与警告",
		"it always waits for your confirmation on the card before it applies",
		"the page lists its changes and asks you to confirm before it saves",
		"页面会列出变更，保存前请你确认",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("ai/functions.js lacks %q", want)
		}
	}
	for _, gone := range []string{"confirmations off", "confirmations on", "unless you turned", "关闭了确认", "关闭时直接保存", "无需确认"} {
		if strings.Contains(s, gone) {
			t.Errorf("ai/functions.js still says %q", gone)
		}
	}
}

// TestAssistantWriteWording: the pages say who applies and writes — a user
// whose level is apply or write, not apply alone — and a failed or invalid
// proposal and a failed audit entry have Ask AI.
func TestAssistantWriteWording(t *testing.T) {
	files := map[string][]string{
		"ai/functions.js": {"a person whose level is apply or write applies after a second confirm", "级别为 apply 或 write 的人再次确认后应用"},
		"ai/proposals.js": {"level is apply or write applies proposals", "级别为 apply 或 write 的用户才能应用提案",
			"level is apply or write sees every user", "级别为 apply 或 write 的用户在此可看到所有用户的提案",
			"['pr.ask.msg'", "FitAI.askButton(function () {", "(v.error || !v.valid)"},
		"ai/mcp.js":    {"a person whose level is apply or write applies them there", "级别为 apply 或 write 的人才能在那里应用"},
		"ai/skills.js": {"level is apply or write changes skills", "级别为 apply 或 write 的用户可以修改技能"},
		"ai/audit.js":  {"['au.ask'", "function failureAsk(e)", "['failed', 'refused', 'expired', 'error'].indexOf(e.outcome)", "label: false"},
	}
	for file, wants := range files {
		b, err := fs.ReadFile(Pages(), file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
	}
}

// TestACMEPageCA: the ACME page offers Let's Encrypt, ZeroSSL and Custom, and no second Let's Encrypt entry; choosing one
// writes its directory (Let's Encrypt's left out, as the default), Custom clears a preset's URL so a new one is typed, and
// the picker follows a directory typed below, and forgets a Custom pick once the config is read again. ZeroSSL sets
// external_account_binding with where its values come from; a secret field is masked in the form.
func TestACMEPageCA(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "gateway/modules.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"function caCard(C)", "var acmeCAs = [",
		config.ACMEDirectoryLetsEncrypt, config.ACMEDirectoryZeroSSL,
		"['ca.title', 'Certificate authority', '证书颁发机构']",
		"['ca.custom', 'Custom', '自定义']",
		"['ca.zerossl.eab', 'ZeroSSL registers an account only with external account binding:",
		"['ca.ask', 'Which certificate authority should this fit use, and how do I set up ZeroSSL\\'s external account binding?'",
		"'https://app.zerossl.com/developer'",
		"if (ca.def) delete draft.acme.directory",
		"else draft.acme.directory = ca.directory",
		"if (!now || acmePresetDirectory(now)) delete draft.acme.directory",
		"var now = draft.acme.directory || ''",
		"draft.acme.external_account_binding = { kid: '', hmac_key: '' }",
		"acmePick === 'custom' ? 'custom' : 'letsencrypt'",
		"body.querySelector('[data-path=\"acme.directory\"] .cf-ctl input')",
		"input.addEventListener('input'",
		"sel.value = acmeCA(v).id",
		"window.addEventListener('fit:config', function () { acmePick = ''; })",
		"C.reveal(ca.id === 'custom' ? 'acme.directory' : 'acme.external_account_binding')",
		"skill: 'tls-acme'",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("gateway/modules.js lacks %q", want)
		}
	}
	// One Let's Encrypt is enough: its staging CA is a directory typed in acme.directory, not an entry of its own.
	for _, unwanted := range []string{"{ id: 'staging'", config.ACMEDirectoryLetsEncryptStaging} {
		if strings.Contains(s, unwanted) {
			t.Errorf("gateway/modules.js still has %q", unwanted)
		}
	}
	form, err := fs.ReadFile(Pages(), "gateway/config.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"type: secret ? 'password' : numeric ? 'number' : 'text'", "secretName(toks[toks.length - 1])"} {
		if !strings.Contains(string(form), want) {
			t.Errorf("gateway/config.js lacks %q", want)
		}
	}
}
