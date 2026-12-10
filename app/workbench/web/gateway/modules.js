// The gateway's and the system's modules that edit the config (the admin server module): listeners, the reverse
// proxy (routes and upstreams), the forward proxy, layer 4 services, TLS, the cache zones, then the rest of the
// config's members, the config as JSON and the config's history. They share config.js's draft and its save bar.
// Needs ui.js, workbench.js and config.js. A route of the Routes page, and an upstream with backends down on the
// Upstreams page, have an Ask AI button (I128) that asks the skill diagnose about it.
//
// 编辑配置的网关与系统模块（admin 服务端模块）：监听、反向代理（路由与上游）、正向代理、四层代理、TLS、缓存，以及
// 配置的其余成员、JSON 形式的配置与配置历史。它们共用 config.js 的草稿与保存栏。依赖 ui.js、workbench.js 与 config.js。
// “路由”页的每条路由，以及“上游”页中有后端不可用的上游，都有“问 AI”按钮（I128），以技能 diagnose 诊断它。
(function () {
  'use strict';

  // [key, en, zh] / [键, 英文, 中文]
  var WORDS = [
    ['m.reverse', 'Reverse proxy', '反向代理'], ['m.forward', 'Forward proxy', '正向代理'],
    ['m.l4', 'L4 proxy', '四层代理'], ['m.tls', 'TLS', 'TLS 证书'], ['m.cache', 'Cache', '缓存'],
    ['m.config', 'General config', '通用配置'], ['m.json', 'JSON', 'JSON'], ['m.versions', 'Config history', '配置历史'],
    ['m.check', 'Consistency', '一致性检查'], ['m.logs', 'Logs', '日志'],
    ['s.routes', 'Routes', '路由'], ['s.upstreams', 'Upstreams', '上游'],
    ['s.services', 'Layer 4 services', '四层服务'], ['s.auto_https', 'Automatic HTTPS', '自动 HTTPS'], ['s.acme', 'ACME', 'ACME'],
    ['s.certs', 'Certificates', '证书'], ['s.zones', 'Cache zones', '缓存区'],
    ['s.cache.general', 'General', '通用'],
    ['s.cache.general.note', 'The defaults of every cache zone: how much memory a zone keeps, how long a response that names no lifetime stays fresh, and whether the least recently used responses go when a zone is full. A route\'s cache middleware may set its own max_size or default_ttl; these fill in what it leaves out.', '每个缓存区的默认值：区保留多少内存、没有自带有效期的响应保持多久，以及区满时是否淘汰最久未用的响应。路由的 cache 中间件可设置自己的 max_size 或 default_ttl；未设置时取这里的值。'],
    ['s.log', 'Log', '日志'], ['s.access_log', 'Access log', '访问日志'], ['s.telemetry', 'Telemetry', '遥测'],
    ['s.metrics', 'Metrics', '指标'], ['s.pprof', 'Profiling', '性能剖析'], ['s.limits', 'Limits', '限制'], ['s.engine', 'Engine', '引擎'],
    ['s.providers', 'Providers', '配置来源'], ['s.tunnel', 'Tunnel roles', '隧道角色'], ['s.llm', 'LLM roles', 'LLM 角色'],
    ['s.webrtc', 'WebRTC', 'WebRTC'], ['s.other', 'Other', '其他'], ['s.json', 'Config as JSON', 'JSON 配置'],
    ['s.versions', 'Config history', '配置历史'],
    // routes / 路由
    ['r.all', 'All', '全部'], ['r.add', 'Add route', '添加路由'], ['r.none', 'No routes here.', '这里还没有路由。'],
    ['r.reverse.note', 'Routes match requests and hand them to a handler: proxy passes them to an upstream, static serves files, respond answers itself. Forward proxy routes are on their own page.',
      '路由匹配请求并交给处理器：proxy 转发到上游，static 提供静态文件，respond 直接应答。正向代理路由在其单独的页面中。'],
    ['r.raw.note', 'This is the routes member of the config: every route, the forward proxy routes of the forward proxy page included, not only the ones this page shows.',
      '这是配置的 routes 成员：全部路由，也包括“正向代理”页面编辑的正向代理路由，而不只是本页显示的那些。'],
    ['fw.note', 'Routes whose handler is forward_proxy: HTTP CONNECT proxying for the clients listed (other methods are answered 405). Listeners can also serve SOCKS5 with the socks protocol.',
      '处理器为 forward_proxy 的路由：为所列客户端提供 HTTP CONNECT 代理（其他方法回 405）。监听也可以通过 socks 协议提供 SOCKS5 代理。'],
    ['fw.add', 'Add forward proxy route', '添加正向代理路由'], ['fw.none', 'No forward proxy route yet.', '还没有正向代理路由。'],
    ['fw.socks', 'Listeners serving SOCKS: {list}', '提供 SOCKS 的监听：{list}'],
    ['u.add', 'Add upstream', '添加上游'], ['sv.add', 'Add service', '添加服务'],
    ['u.up', '{up} / {all} up', '{up} / {all} 可用'], ['u.addrs', '{n} addresses', '{n} 个地址'],
    // Ask AI (I128): what is asked of the assistant / “问 AI”：向助手提的问题
    ['r.ask', 'Diagnose the route {name}: does it answer, and does it fail or run slow?', '诊断路由 {name}：它是否正常应答？是否失败或变慢？'],
    ['r.port', 'Listener {port}', '监听 {port}'],
    ['r.port.note', 'Only what serves this listener is listed below; a route that names no listeners serves every one.', '下面只列出服务该监听的内容；未写监听的路由服务于全部监听。'],
    ['r.all', 'Show every listener', '显示全部监听'],
    ['u.ask', 'The upstream {name} has {down} of {all} backends down. Why, and what should I fix?',
      '上游 {name} 的 {all} 个后端中有 {down} 个不可用。原因是什么？应该修复什么？'],
    // TLS / 证书
    ['c.note', 'The certificates served now: explicit listener TLS and automatic HTTPS are both listed, with their type. The configured certificates are managed in the table below; each listener\'s other TLS settings are edited here too, and the certificates Automatic HTTPS obtains with ACME are managed on the Automatic HTTPS and ACME pages.',
      '当前提供的证书：显式监听的 TLS 与自动 HTTPS 都会列出并标注类型。已配置的证书在下面的表格中管理；各监听其余的 TLS 设置也在此编辑；自动 HTTPS 用 ACME 获得的证书在“自动 HTTPS”与 ACME 页面管理。'],
    ['c.tls', 'Explicit listener TLS', '显式监听的 TLS'],
    ['c.nolisteners', 'No explicit listener TLS is configured; the certificates above are provided by automatic HTTPS.', '没有显式配置 TLS 的监听；上方证书由自动 HTTPS 提供。'],
    ['c.raw.note', 'This is the listeners member of the config: every listener, whole, not only its tls.', '这是配置的 listeners 成员：全部监听的完整内容，而不只是其 tls。'],
    ['c.port', 'Listener {port}', '监听 {port}'],
    ['c.port.note', 'Only this listener\'s TLS is shown below; its certificates, and those all TLS listeners serve, are in the table above and every listener is on the full page.', '下面只显示该监听的 TLS；它的证书与所有 TLS 监听共用的证书在上面的表格中；全部监听在完整页面中。'],
    ['c.certs.port', 'Certificates of {port}', '{port} 的证书'],
    ['c.tls.port', '{port} TLS', '{port} 的 TLS'],
    ['c.noport', 'No listener is named {port}.', '没有名为 {port} 的监听。'],
    ['c.auto.note', 'HTTPS by default makes the listeners for a config that writes none: HTTPS on https_port, with certificates for the routes\' and hosts\' names, and HTTP on http_port only to redirect. A listener whose tls is empty gets its certificates too.', '默认 HTTPS 为未写监听的配置生成监听：在 https_port 上提供 HTTPS，为路由与 hosts 中的名称获取证书，并在 http_port 上仅作重定向。tls 为空的监听也因此获得证书。'],
    ['c.auto.port', 'The listener {port}, made by automatic HTTPS', '自动 HTTPS 生成的监听 {port}'],
    ['c.acme.port', 'ACME settings for the listener {port}', '监听 {port} 的 ACME 设置'],
    ['c.configured', 'Configured certificates', '已配置的证书'],
    ['c.configured.note', 'The certificates from files: those of all TLS listeners, then each listener\'s own. Add, edit, delete or turn one off; Save and apply makes the change. A disabled certificate keeps its files and settings, and is not served. A certificate of all TLS listeners is served by the listeners HTTPS by default makes too.',
      '从文件加载的证书：先列出所有 TLS 监听共用的，再列出各监听自己的。可添加、编辑、删除或停用；修改由“保存并应用”生效。停用的证书保留其文件与设置，但不再提供。所有 TLS 监听共用的证书也由默认 HTTPS 生成的监听提供。'],
    ['c.all.listeners', 'All TLS listeners', '全部 TLS 监听'],
    ['c.add', 'Add certificate', '添加证书'], ['c.add.title', 'Add certificate', '添加证书'],
    ['c.add.note', 'The files are read on the fit host, by path, when the config is applied. All TLS listeners serve it, the listeners HTTPS by default makes included; a listener may have its own instead.',
      '文件按路径在 fit 所在主机上读取，在配置应用时生效。所有 TLS 监听都提供它（含默认 HTTPS 生成的监听）；也可以只加到某个监听。'],
    ['c.edit.title', 'Edit certificate', '编辑证书'],
    ['c.edit.note', 'The listener stays as it is; the files are read on the fit host, by path, when the config is applied.', '监听不变；文件按路径在 fit 所在主机上读取，在配置应用时生效。'],
    ['c.listener', 'Listener', '监听'], ['c.certfile', 'Certificate file', '证书文件'], ['c.keyfile', 'Key file', '私钥文件'],
    ['c.state', 'State', '状态'], ['c.on', 'Enabled', '已启用'], ['c.off', 'Disabled', '已停用'],
    ['c.none', 'No certificate from files is configured. Add one (all TLS listeners serve it), or use ACME on the Automatic HTTPS page.', '还没有从文件加载的证书。添加一个（所有 TLS 监听都会提供），或在“自动 HTTPS”页使用 ACME。'],
    ['c.need.listener', 'Add a listener first: a certificate belongs to one.', '请先添加监听：证书属于某个监听。'],
    ['c.need.files', 'Enter the certificate file and the key file.', '请填写证书文件与私钥文件。'],
    ['c.del.q', 'Delete the certificate {file}?', '删除证书 {file}？'],
    // cache / 缓存
    ['z.routes', 'Cached routes', '缓存的路由'],
    ['z.routes.note', 'Routes with the cache middleware: its zone, sizes and rules are set in each route\'s middleware.', '带 cache 中间件的路由：缓存区、大小与规则在各路由的中间件中设置。'],
    ['z.routes.none', 'No route has the cache middleware.', '没有带 cache 中间件的路由。'],
    ['z.zone', 'Zone', '缓存区'], ['z.keys', 'Keys', '键'], ['z.bytes', 'Memory', '内存'], ['z.disk', 'Disk entries', '磁盘条目'],
    ['z.diskbytes', 'Disk', '磁盘'], ['z.path', 'Disk path', '磁盘路径'], ['z.none', 'No cache zone is in use: add the cache middleware to a route.', '没有使用中的缓存区：在路由中添加 cache 中间件。'],
    ['z.purge', 'Purge', '清除'], ['z.purgeall', 'Purge all', '全部清除'], ['z.anyzone', 'Every zone', '所有缓存区'],
    ['z.urls', 'URLs, one per line (absolute, as requests name them)', 'URL，每行一个（绝对 URL，与请求一致）'],
    ['z.tags', 'Tags, one per line (Cache-Tag / Surrogate-Key)', '标签，每行一个（Cache-Tag / Surrogate-Key）'],
    ['z.all', 'Everything in the zone', '清除缓存区中的全部内容'], ['z.purged', '{n} keys purged.', '已清除 {n} 个键。'],
    ['z.need', 'Name URLs, tags, or everything.', '请填写 URL、标签，或选择全部清除。'],
    ['z.all.q', 'Purge everything zone {zone} keeps?', '清除缓存区 {zone} 中的全部内容？'], ['z.every', 'every zone', '所有缓存区'],
    // system / 系统
    ['role.note', 'A role set here starts when the config is applied, and stops when it is left out. Its own pages show in this menu once it runs.',
      '在这里设置的角色在配置应用后启动，移除后停止。角色运行后，其页面会出现在菜单中。'],
    ['pprof.note', 'While pprof is set, the Admin API serves Go\'s runtime profiles at /debug/pprof/ on its own address (admin.address, 127.0.0.1:2019 by default), behind its token; the console does not serve them. Save and apply turns them on or off at once, with no restart; leave pprof out when done. Then, for example: go tool pprof http://127.0.0.1:2019/debug/pprof/profile?seconds=30',
      '设置 pprof 后，Admin API 在其自己的地址（admin.address，默认 127.0.0.1:2019）的 /debug/pprof/ 上提供 Go 运行时的性能剖析数据，需其令牌访问；控制台不提供。“保存并应用”后立即开启或关闭，无需重启；用完后移除 pprof。例如：go tool pprof http://127.0.0.1:2019/debug/pprof/profile?seconds=30'],
    ['other.none', 'Every member of the config has its own page.', '配置的每个成员都有自己的页面。'],
    ['j.draft', 'Draft', '草稿'], ['j.effective', 'Effective', '生效配置'],
    ['j.note', 'The whole config as JSON, admin aside when fit keeps its config in admin.store. Edits here are the same draft the forms edit; Save and apply checks it and applies it as one.',
      '整个配置的 JSON（fit 使用 admin.store 保存配置时不含 admin）。这里的修改与各表单编辑的是同一份草稿；“保存并应用”会校验并整体应用。'],
    ['j.bad', 'Does not parse: {e}', '无法解析：{e}'], ['j.import', 'Open file', '打开文件'], ['j.drop', 'Drop a .json file to load it into the editor', '放下 .json 文件以载入编辑器'], ['j.export', 'Download', '下载'],
    ['j.format', 'Format', '格式化'], ['j.eff.note', 'The config as it runs: the base config with what the providers provide, read only.', '实际运行的配置：基础配置加上各配置来源提供的内容，只读。'],
    ['j.precedence', 'Precedence', '优先级'], ['j.sources', 'Sources', '来源'], ['j.path', 'Path', '路径'], ['j.source', 'Source', '来源'],
    ['v.version', 'Config version', '配置版本'], ['v.applied', 'Applied', '应用时间'], ['v.source', 'Source', '来源'], ['v.size', 'Size', '大小'],
    ['v.etag', 'ETag', 'ETag'], ['v.running', 'running', '运行中'], ['v.view', 'View', '查看'], ['v.rollback', 'Roll back', '回滚'],
    ['v.title', 'Config version {v}', '配置版本 {v}'], ['v.review', 'rolling back to {v}, as a new version', '回滚到 {v}（作为新版本）'], ['v.rollback.q', 'Apply {v} again, as a new version?', '将 {v} 重新应用为一个新版本？'],
    ['v.dirty.q', 'Rolling back discards the changes not saved. Go on?', '回滚会放弃尚未保存的修改。继续？'],
    ['v.done', 'Applied {v} again, as {new}.', '已重新应用 {v} 为 {new}。'],
    ['v.note', 'The configs applied, newest first, as many as fit keeps, each as v<number>-<start of its hash>. Rolling back applies an old one again as a new version.',
      '已应用的配置，最新的在前，保留数量由 fit 决定，每项为 v<序号>-<哈希前几位>。回滚即把旧配置重新应用为新版本。']
  ];

  var ROLES = { tunnel: 1, llm: 1 };
  // The config's members the Global menu edits, and those edited on a page of their own: the feature pages in
  // features.js, and the protocol pages above. A member in ELSEWHERE is not listed by the "other" page either.
  // Global 菜单编辑的成员，以及在各自独立页面编辑的成员（features.js 中的功能页面与上面的协议页面）。“其他”页面也不再列出它们。
  var SYS = ['log', 'access_log', 'telemetry', 'metrics', 'pprof', 'limits', 'engine', 'providers'];
  var ELSEWHERE = { listeners: 1, routes: 1, upstreams: 1, services: 1, hosts: 1, auto_https: 1, acme: 1, admin: 1, cache: 1,
    tunnel: 1, llm: 1, webrtc: 1, streaming: 1, media_auth: 1, sync: 1, bittorrent: 1 };
  var SYS_ICONS = { log: 'log', access_log: 'book', telemetry: 'activity', metrics: 'activity', pprof: 'zap', limits: 'shield', engine: 'cpu',
    providers: 'plug', other: 'cube' };

  // restMembers is the config's members that no other page edits: what the "other" page owns. / 其余无页面编辑的成员。
  function restMembers(C) {
    return C.sections().filter(function (s) { return !ELSEWHERE[s] && SYS.indexOf(s) < 0; });
  }

  function isForward(r) { return !!(r && r.handler && r.handler.module === 'forward_proxy'); }
  function isCached(r) { return !!(r && (r.middleware || []).some(function (m) { return m && m.module === 'cache'; })); }
  function uniqueName(list, base) {
    var names = {};
    (list || []).forEach(function (x) { if (x && x.name) names[x.name] = 1; });
    for (var i = 1; ; i++) if (!names[base + '-' + i]) return base + '-' + i;
  }

  // Where each problem is edited. / 每个问题所在的编辑页面。
  var placed = false;
  function places(C) {
    if (placed) return;
    placed = true;
    C.place(function (path, d) {
      var m = /^([A-Za-z_]+)(?:\[(\d+)\])?/.exec(path);
      if (!m) return null;
      var sec = m[1], i = m[2];
      switch (sec) {
        case 'listeners': return /^listeners\[\d+\]\.tls\b/.test(path) ? '#/gw.tls/certs' : '#/gw.listeners/listeners';
        case 'routes': return i != null && isForward((d.routes || [])[+i]) ? '#/gw.forward/routes' : '#/gw.reverse/routes';
        case 'upstreams': return '#/gw.reverse/upstreams';
        case 'services': return '#/gw.l4/services';
        case 'hosts': return '#/hosts/hosts';
        case 'auto_https': case 'acme': return '#/gw.tls/' + sec;
        case 'admin': return null;
        // The feature members' pages are registered by features.js (sync's by sync/sync.js, bittorrent's by
        // bittorrent/bittorrent.js); nothing here claims them, or the "other" page, which no longer edits them.
        // 功能成员的页面由 features.js 注册（sync 的由 sync/sync.js，bittorrent 的由 bittorrent/bittorrent.js）；
        // 此处不认领它们，也不再指向“其他”页面。
        case 'tunnel': case 'llm': case 'webrtc': case 'streaming': case 'media_auth': case 'sync': case 'bittorrent': return null;
      }
      return SYS.indexOf(sec) >= 0 ? '#/sys.config/' + sec : '#/sys.config/other';
    });
  }

  // edit is the route of a page that edits the config; opts.members are the config members it edits (for the
  // UI/.conf/.yaml/.json tabs), opts.rawNote a note shown above the raw text. / 编辑配置的页面路由；opts 见 config.js 的 page。
  function edit(UI, sh, nav, title, render, opts) {
    var C = FitConfig.with(UI);
    places(C);
    var el = sh.page(nav, title);
    return C.page(el, sh, render, opts);
  }
  function members(names) { return { members: names }; }

  function chips(UI, list) { return list.filter(Boolean).map(function (x) { return typeof x === 'string' ? UI.h('span.muted.small', x) : x; }); }

  // askOf is an Ask AI button (ai/ask.js), or null without the assistant. / “问 AI”按钮，没有助手时为 null。
  function askOf(spec, o) { return window.FitAI && FitAI.askButton ? FitAI.askButton(spec, o) : null; }
  // routeAsk asks diagnose about a route: its name as the input route, its match, handler and upstream as the
  // selection. / routeAsk 让 diagnose 诊断一条路由：名称为输入 route，匹配、处理器与上游为选中项。
  function routeAsk(UI, r) {
    return function () {
      var m = (r && r.match) || {}, p = (r && r.handler && r.handler.params) || {};
      var name = (r && r.name) || [].concat(m.host || [], m.path || []).join(' ') || '?';
      return { skill: 'diagnose', message: UI.t('r.ask', { name: name }), inputs: { route: (r && r.name) || '' },
        selection: { route: { name: r && r.name, match: r && r.match, handler: r && r.handler && r.handler.module,
          upstream: typeof p.upstream === 'string' ? p.upstream : undefined, listeners: r && r.listeners,
          middleware: ((r && r.middleware) || []).map(function (mw) { return mw && mw.module; }) } } };
    };
  }
  // upstreamAsk asks diagnose about an upstream with backends down: the routes that proxy to it as the input route.
  // upstreamAsk 让 diagnose 诊断有后端不可用的上游：代理到它的路由作为输入 route。
  function upstreamAsk(UI, u, hl, routes) {
    return function () {
      var names = (routes || []).filter(function (r) {
        var p = r && r.handler && r.handler.params;
        return p && p.upstream === u.name;
      }).map(function (r) { return r.name; }).filter(Boolean);
      return { skill: 'diagnose', message: UI.t('u.ask', { name: u.name, down: hl.all - hl.up, all: hl.all }),
        inputs: { route: names.join(', ') },
        selection: { upstream: { name: u.name, addresses: u.addresses, load_balancing: u.load_balancing, up: hl.up, all: hl.all,
          backends: hl.backends }, routes: names } };
    };
  }

  function routeChips(UI, r) {
    var h = UI.h, m = (r && r.match) || {}, out = [];
    if (r && r.handler && r.handler.module) out.push(UI.badge(r.handler.module, 'primary'));
    (m.host || []).slice(0, 2).forEach(function (x) { out.push(h('code.small', x)); });
    (m.path || []).slice(0, 2).forEach(function (x) { out.push(h('code.small', x)); });
    if (m.method && m.method.length) out.push(h('span.muted.small', m.method.join(',')));
    var p = r && r.handler && r.handler.params;
    if (p && p.upstream) out.push(h('span.muted.small', '→ ' + p.upstream));
    if (r && r.listeners && r.listeners.length) out.push(h('span.muted.small', '@' + r.listeners.join(',')));
    out.push(askOf(routeAsk(UI, r), { label: false }));
    return chips(UI, out);
  }

  // ---- Reverse proxy / 反向代理 ----
  WB.module({
    id: 'gw.reverse', server: 'admin', group: 'gateway', order: 3, icon: 'route', label: 'm.reverse', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'routes', icon: 'route', label: 's.routes' }, { id: 'upstreams', icon: 'server', label: 's.upstreams' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      var sel = 'all';
      // deep is the ?handler=<module> the page was entered with, so that an Engine menu link lands on that handler's
      // routes: it is applied once per visit, and a tab clicked afterwards keeps its own choice.
      // deep 是进入页面时的 ?handler=<module>，使引擎菜单的链接落到该处理器的路由上：每次访问只采用一次，之后点击的标签页保留
      // 自己的选择。
      var deep = null;
      function routesPage() {
        deep = null;
        edit(UI, sh, 'routes', t('s.routes'), function (body) {
          var C = FitConfig.with(UI), port = C.pagePort();
          // ?mw=1 narrows the list to the routes that take middleware (the Listeners menu's Other middleware).
          // ?mw=1 把列表限定为带中间件的路由（监听菜单的“其他中间件”）。
          var mw = /[?&]mw=1\b/.test(location.hash);
          function hasMW(r) { return ((r && r.middleware) || []).some(function (m) { return m && m.module !== 'cache'; }); }
          var rs = (C.draft.routes || []).filter(function (r) { return !isForward(r) && C.servesPort(r, port) && (!mw || hasMW(r)); });
          var mods = {};
          rs.forEach(function (r) { if (r && r.handler && r.handler.module) mods[r.handler.module] = (mods[r.handler.module] || 0) + 1; });
          // A problem's link wins over the deep link, so that its route is shown even when filtered. / 问题链接优先于深链，使其路由显示。
          var want = null;
          var q = /[?&]handler=([^&]+)/.exec(location.hash);
          if (q) { try { want = decodeURIComponent(q[1]); } catch (e) { want = q[1]; } }
          if (C.focus && C.focus.indexOf('routes') === 0) { sel = 'all'; deep = want || deep; } else if (want && mods[want] && want !== deep) {
            sel = want;
            deep = want;
          }
          if (sel !== 'all' && !mods[sel]) sel = 'all';
          var items = [['all', t('r.all') + ' · ' + rs.length]].concat(Object.keys(mods).sort().map(function (k) { return [k, k + ' · ' + mods[k]]; }));
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('r.reverse.note')));
          if (port) body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('r.port', { port: port }), ' ', t('r.port.note'), ' ',
            h('a', { href: '#/gw.reverse/routes' }, t('r.all'))));
          body.appendChild(UI.tabs(items, sel, function (k) { sel = k; C.redraw(); }));
          body.appendChild(C.section('routes', {
            noDoc: true, addLabel: t('r.add'), empty: t('r.none'),
            filter: function (r) { return !isForward(r) && C.servesPort(r, port) && (!mw || hasMW(r)) && (sel === 'all' || (r && r.handler && r.handler.module) === sel); },
            make: function (arr) {
              var mod = sel === 'all' ? 'proxy' : sel;
              var r = { name: uniqueName(arr, 'route'), handler: { module: mod } };
              var ups = C.draft.upstreams || [];
              if (mod === 'proxy' && ups.length && ups[0].name) r.handler.params = { upstream: ups[0].name };
              if (port) r.listeners = [port];
              return r;
            },
            chips: function (r) { return routeChips(UI, r); }
          }));
        }, { members: ['routes'], rawNote: t('r.raw.note') });
      }
      function upstreamsPage() {
        var el = sh.page('upstreams', t('s.upstreams'));
        var health = {};
        UI.api('GET', '/api/status').then(function (st) {
          (st.upstreams || []).forEach(function (u) {
            health[u.name] = { up: u.backends.filter(function (b) { return b.up; }).length, all: u.backends.length,
              backends: u.backends.map(function (b) { return { address: b.address, up: b.up, probed_down: b.probed_down, in_flight: b.in_flight, succeeded: b.succeeded, failed: b.failed }; }) };
          });
        }).catch(function () { /* health is extra / 健康状态只是附加信息 */ }).then(function () {
          var C = FitConfig.with(UI);
          places(C);
          C.page(el, sh, function (body) {
            body.appendChild(C.section('upstreams', {
              addLabel: t('u.add'),
              make: function (arr) { return { name: uniqueName(arr, 'backend'), addresses: ['127.0.0.1:8081'] }; },
              chips: function (u) {
                var hl = u && health[u.name];
                return chips(UI, [
                  t('u.addrs', { n: ((u && u.addresses) || []).length }),
                  u && u.load_balancing ? UI.badge(u.load_balancing) : null,
                  hl ? UI.badge(t('u.up', hl), hl.up === hl.all ? 'ok' : hl.up ? 'warn' : 'danger', true) : null,
                  hl && hl.up < hl.all ? askOf(upstreamAsk(UI, u, hl, C.draft.routes), { label: false }) : null
                ]);
              }
            }));
          }, { members: ['upstreams'] });
        });
      }
      return { routes: { 'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.reverse'); },
        'routes': routesPage, 'upstreams': upstreamsPage } };
    }
  });

  // ---- Forward proxy / 正向代理 ----
  WB.module({
    id: 'gw.forward', server: 'admin', group: 'gateway', order: 4, icon: 'forward', label: 'm.forward', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'routes', icon: 'forward', label: 'm.forward' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      return {
        routes: {
          'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.forward'); },
          'routes': function () {
            edit(UI, sh, 'routes', t('m.forward'), function (body) {
              var C = FitConfig.with(UI), port = C.pagePort();
              body.appendChild(h('div.callout', UI.icon('info'), ' ', t('fw.note')));
              if (port) body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('r.port', { port: port }), ' ', t('r.port.note'), ' ',
                h('a', { href: '#/gw.forward/routes' }, t('r.all'))));
              var socks = (C.draft.listeners || []).filter(function (l) { return l && (l.socks || (l.protocols || []).indexOf('socks') >= 0); });
              if (socks.length) {
                body.appendChild(h('div.row', UI.icon('listen'), h('span', t('fw.socks', { list: '' })),
                  socks.map(function (l) { return h('a', { href: '#/gw.listeners/listeners' }, UI.badge((l.name || '?') + ' ' + (l.address || ''), 'info')); })));
              }
              body.appendChild(C.section('routes', {
                noDoc: true, addLabel: t('fw.add'), empty: t('fw.none'),
                filter: function (r) { return isForward(r) && C.servesPort(r, port); },
                make: function (arr) {
                  var r = { name: uniqueName(arr, 'forward'), match: { method: ['CONNECT'] },
                    handler: { module: 'forward_proxy', params: { clients: ['127.0.0.1/32'], ports: [443] } } };
                  if (port) r.listeners = [port];
                  return r;
                },
                chips: function (r) {
                  var p = (r && r.handler && r.handler.params) || {};
                  return chips(UI, [(p.clients || []).length ? h('span.muted.small', (p.clients || []).join(', ')) : null,
                    (p.ports || []).length ? h('span.muted.small', ':' + p.ports.join(',')) : null,
                    r && r.listeners && r.listeners.length ? h('span.muted.small', '@' + r.listeners.join(',')) : null]);
                }
              }));
            }, { members: ['routes'], rawNote: t('r.raw.note') });
          }
        }
      };
    }
  });

  // ---- L4 / 四层代理 ----
  WB.module({
    id: 'gw.l4', server: 'admin', group: 'gateway', order: 5, icon: 'layers', label: 'm.l4', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'services', icon: 'layers', label: 's.services' }],
    setup: function (UI, sh) {
      var t = UI.t;
      return {
        routes: {
          'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.l4'); },
          'services': function () {
            edit(UI, sh, 'services', t('s.services'), function (body) {
              var C = FitConfig.with(UI), port = C.pagePort();
              if (port) body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('r.port', { port: port }), ' ', t('r.port.note'), ' ',
                h('a', { href: '#/gw.l4/services' }, t('r.all'))));
              body.appendChild(C.section('services', {
                addLabel: t('sv.add'),
                filter: function (x) { return C.servesPort(x, port); },
                make: function (arr) {
                  var ups = C.draft.upstreams || [], ls = (C.draft.listeners || []).filter(function (l) { return (l.protocols || []).indexOf('tcp') >= 0 || (l.protocols || []).indexOf('udp') >= 0; });
                  // A service runs on a tcp or udp listener: the port named, when it serves those, else the first one that does.
                  // 服务运行在 tcp 或 udp 监听上：所指的端口提供这些协议时用它，否则用第一个提供的。
                  var on = port && ls.some(function (l) { return l.name === port; }) ? port : ls.length && ls[0].name ? ls[0].name : '';
                  return { name: uniqueName(arr, 'service'), listeners: on ? [on] : [], upstream: ups.length && ups[0].name ? ups[0].name : '' };
                },
                chips: function (s) {
                  return chips(UI, [s && s.listeners && s.listeners.length ? '@' + s.listeners.join(',') : null,
                    s && s.upstream ? '→ ' + s.upstream : null,
                    s && s.proxy_protocol ? UI.badge('proxy_protocol ' + s.proxy_protocol) : null]);
                }
              }));
            }, members(['services']));
          }
        }
      };
    }
  });

  // ---- TLS / 证书 ----
  WB.module({
    id: 'gw.tls', server: 'admin', group: 'gateway', order: 6, icon: 'lock', label: 'm.tls', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'certs', icon: 'shield', label: 's.certs' }, { id: 'auto_https', icon: 'lock', label: 's.auto_https' }, { id: 'acme', icon: 'key', label: 's.acme' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      // certs shows the certificates served, then the configured certificates — one row per listener's certificate,
      // with Add, Edit, Delete and an on/off switch, the changes going into the draft to be saved and applied — and
      // then each listener's remaining tls settings (ACME, on-demand TLS, a client CA, the TLS versions), edited in
      // place. / certs 页显示所服务的证书，然后是已配置的证书——每个监听的一张证书一行，可添加、编辑、删除并用开关启停，
      // 修改写入草稿、由“保存并应用”保存——最后是各监听其余的 tls 设置（ACME、按需证书、客户端 CA、TLS 版本），就地编辑。
      function certs() {
        var C = FitConfig.with(UI), port = C.pagePort();
        var box = h('div'), timer = null;
        // load redraws the served certificates from /api/status, into the box shown now. / load 从 /api/status 重绘所服务的
        // 证书，绘制到当前显示的那个框中。
        function load() {
          UI.api('GET', '/api/status').then(function (st) {
            var certs = st.certificates || [];
            if (port) certs = certs.filter(function (c) { return c && c.listener === port; });
            UI.mount(box, FitConfig.certTable(UI, certs, C.draft.listeners || []));
          }).catch(UI.fail);
        }
        function start() {
          if (timer) return;
          timer = UI.every(30000, function () { if (document.body.contains(box)) load(); });
          load();
        }
        // rowsOf lists the configured certificates: those all TLS listeners serve, then each listener's own, disabled
        // ones included. / rowsOf 列出已配置的证书：先列出所有 TLS 监听共用的，再列出各监听自己的，含已停用的。
        function rowsOf() {
          var out = [], certs = C.draft.certificates || [];
          certs.forEach(function (cc, ci) { out.push({ global: true, cc: cc, ci: ci }); });
          var ls = C.draft.listeners || [];
          ls.forEach(function (l, li) {
            if (!l || !l.tls) return;
            if (port && l.name !== port) return;
            (l.tls.certificates || []).forEach(function (cc, ci) { out.push({ l: l, li: li, cc: cc, ci: ci }); });
          });
          return out;
        }
        // changed marks the draft and redraws the page, so that the tls forms below show the same certificates.
        // changed 标记草稿并重绘页面，使下方的 tls 表单与证书表一致。
        function changed() { C.changed(); C.redraw(); }
        // form is the certificate's editor: the listener it belongs to (all TLS listeners, -1, or one of them), the
        // certificate file and the key file. / form 是证书编辑器：它所属的监听（全部 TLS 监听为 -1，或某个监听）、
        // 证书文件与私钥文件。
        function form(owner, cc, isNew) {
          var ls = C.draft.listeners || [];
          var opts = [h('option', { value: 'all', selected: owner < 0 }, t('c.all.listeners'))].concat(ls.map(function (l, i) {
            return h('option', { value: String(i), selected: String(i) === String(owner) }, (l && l.name ? l.name : '#' + (i + 1)) + ' ' + ((l && l.address) || ''));
          }));
          var sel = h('select.select', opts);
          sel.disabled = !isNew;
          var cert = h('input.input', { value: (cc && cc.cert_file) || '', placeholder: '/etc/fit/example.com.pem', spellcheck: 'false' });
          var key = h('input.input', { value: (cc && cc.key_file) || '', placeholder: '/etc/fit/example.com.key', spellcheck: 'false' });
          return {
            body: h('div.form', UI.field(t('c.listener'), sel), UI.field(t('c.certfile'), cert), UI.field(t('c.keyfile'), key)),
            read: function () {
              if (!cert.value.trim() || !key.value.trim()) return null;
              return { owner: sel.value === 'all' ? -1 : +sel.value, cert_file: cert.value.trim(), key_file: key.value.trim() };
            }
          };
        }
        // add opens the editor for a new certificate, on the port the page names when it has one, else for all TLS
        // listeners. / add 打开新证书的编辑器；页面带端口时默认加到该监听，否则加到所有 TLS 监听。
        function add() {
          var ls = C.draft.listeners || [], owner = -1;
          ls.forEach(function (l, i) { if (port && l.name === port) owner = i; });
          var f = form(owner, null, true);
          UI.modal({
            title: t('c.add.title'),
            body: h('div.stack', h('div.callout', UI.icon('info'), ' ', t('c.add.note')), f.body),
            actions: [{ label: t('cancel') }, { label: t('c.add'), kind: 'primary', onclick: function () {
              var v = f.read();
              if (!v) { UI.toast(t('c.need.files'), 'error'); return false; }
              if (v.owner < 0) {
                C.draft.certificates = C.draft.certificates || [];
                C.draft.certificates.push({ cert_file: v.cert_file, key_file: v.key_file });
              } else {
                var l = ls[v.owner];
                l.tls = l.tls || {};
                l.tls.certificates = l.tls.certificates || [];
                l.tls.certificates.push({ cert_file: v.cert_file, key_file: v.key_file });
              }
              changed();
            } }]
          });
        }
        // editCert opens the editor for a configured certificate. / editCert 打开已配置证书的编辑器。
        function editCert(row) {
          var f = form(row.global ? -1 : row.li, row.cc, false);
          UI.modal({
            title: t('c.edit.title'),
            body: h('div.stack', h('div.callout', UI.icon('info'), ' ', t('c.edit.note')), f.body),
            actions: [{ label: t('cancel') }, { label: t('save'), kind: 'primary', onclick: function () {
              var v = f.read();
              if (!v) { UI.toast(t('c.need.files'), 'error'); return false; }
              row.cc.cert_file = v.cert_file;
              row.cc.key_file = v.key_file;
              changed();
            } }]
          });
        }
        // del removes a configured certificate, after asking. / del 询问后删除一张已配置的证书。
        function del(row) {
          UI.confirm(t('c.del.q', { file: row.cc.cert_file || '—' }), t('delete'), true).then(function (ok) {
            if (!ok) return;
            if (row.global) {
              C.draft.certificates.splice(row.ci, 1);
            } else {
              row.l.tls.certificates.splice(row.ci, 1);
            }
            changed();
          });
        }
        // configured is the table of the certificates the config holds, each with its state and actions.
        // configured 是配置中证书的表格，各含状态与操作。
        function configured() {
          var rows = rowsOf();
          return UI.table([
            { label: t('c.listener'), render: function (r) {
              if (r.global) return UI.badge(t('c.all.listeners'), 'primary', true);
              return h('span', h('b', (r.l && r.l.name) || '#' + (r.li + 1)), ' ', h('code.small', (r.l && r.l.address) || ''));
            } },
            { label: t('c.certfile'), render: function (r) { return h('code.small', r.cc.cert_file || '—'); } },
            { label: t('c.keyfile'), render: function (r) { return h('code.small', r.cc.key_file || '—'); } },
            { label: t('c.state'), render: function (r) {
              var cb = h('input.state-bar__sw', {
                type: 'checkbox', checked: !r.cc.disabled, disabled: UI.readOnly(),
                title: t(r.cc.disabled ? 'c.off' : 'c.on'), 'aria-label': t('c.state')
              });
              cb.onchange = function () { r.cc.disabled = !cb.checked; changed(); };
              return h('span.row', UI.badge(t(r.cc.disabled ? 'c.off' : 'c.on'), r.cc.disabled ? 'warn' : 'ok', true), cb);
            } },
            { label: '', cls: 'actions', render: function (r) {
              var eb = UI.btn(t('edit'), 'edit', function () { editCert(r); }, 'ghost sm');
              var db = UI.btn(t('delete'), 'trash', function () { del(r); }, 'ghost sm danger');
              eb.disabled = UI.readOnly();
              db.disabled = UI.readOnly();
              return h('span.btn-row', { style: { justifyContent: 'flex-end' } }, eb, db);
            } }
          ], rows, { empty: t('c.none') });
        }
        edit(UI, sh, 'certs', port ? t('s.certs') + ' · ' + port : t('s.certs'), function (body) {
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('c.note')));
          if (port) body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('c.port', { port: port }), ' ',
            h('a', { href: '#/gw.tls/certs' }, t('r.all'))));
          body.appendChild(UI.card(port ? t('c.certs.port', { port: port }) : t('s.certs'), box, null, true));
          var addBtn = UI.btn(t('c.add'), 'plus', add, 'primary sm');
          addBtn.disabled = UI.readOnly();
          body.appendChild(UI.card(t('c.configured'), h('div.stack',
            h('div.small.muted', t('c.configured.note')), configured()), addBtn, true));
          var ls = C.draft.listeners || [];
          // A ?port= link from the Listeners menu shows that listener's tls alone; the certificates are the table above.
          // 监听菜单的 ?port= 链接只显示该监听的 tls；证书由上面的表格管理。
          var rows = ls.map(function (l, i) { return { l: l, i: i }; });
          if (port) rows = rows.filter(function (x) { return x.l && x.l.name === port; });
          var forms = rows.map(function (x) {
            return h('div.stack', h('b', (x.l && x.l.name) || '#' + (x.i + 1), ' ', h('code.small', (x.l && x.l.address) || '')),
              C.subsection('listeners[' + x.i + '].tls', { noDoc: x.i > 0, omit: ['certificates'] }));
          });
          if (port && !forms.length) forms.push(UI.empty(t('c.noport', { port: port })));
          body.appendChild(UI.card(port ? t('c.tls.port', { port: port }) : t('c.tls'), forms.length ? h('div.stack', forms) : UI.empty(t('c.nolisteners')), null, true));
          start();
        }, { members: ['listeners'], rawNote: t('c.raw.note') });
      }
      // autoHTTPS is the Automatic HTTPS page: the whole member, or with ?port=http|https the part of it that makes that
      // listener — HTTP :80, the redirect, or HTTPS :443. / autoHTTPS 即自动 HTTPS 页：整个成员；带 ?port=http|https 时只
      // 显示生成该监听的那部分——HTTP :80 的重定向，或 HTTPS :443。
      function autoHTTPS() {
        var port = FitConfig.with(UI).pagePort();
        var part = port === 'http' ? ['http_port', 'disable_redirects'] : port === 'https' ? ['https_port', 'disable'] : null;
        edit(UI, sh, 'auto_https', t('s.auto_https') + (part ? ' · ' + port : ''), function (body) {
          var C = FitConfig.with(UI);
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('c.auto.note')));
          if (part) {
            body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('c.auto.port', { port: port }), ' ',
              h('a', { href: '#/gw.tls/auto_https' }, t('r.all'))));
            body.appendChild(C.section('auto_https', { only: part }));
          } else {
            body.appendChild(C.section('auto_https'));
          }
        }, members(['auto_https']));
      }
      function acme() {
        var port = FitConfig.with(UI).pagePort();
        edit(UI, sh, 'acme', t('s.acme') + (port ? ' · ' + port : ''), function (body) {
          if (port) body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('c.acme.port', { port: port }), ' ',
            h('a', { href: '#/gw.tls/acme' }, t('r.all'))));
          body.appendChild(FitConfig.with(UI).section('acme'));
        }, members(['acme']));
      }
      return { routes: { 'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.tls'); },
        'certs': certs, 'auto_https': autoHTTPS, 'acme': acme } };
    }
  });


  // ---- Cache / 缓存 ----
  WB.module({
    id: 'gw.cache', server: 'admin', group: 'gateway', order: 7, icon: 'disk', label: 'm.cache', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'general', icon: 'settings', label: 's.cache.general' }, { id: 'zones', icon: 'disk', label: 's.zones' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      function bytes(n) { return n == null ? '—' : n < 1024 ? n + ' B' : n < 1048576 ? (n / 1024).toFixed(1) + ' KiB' : UI.fmtMB(n / 1048576); }
      function purge(req) {
        return UI.api('POST', '/api/cache/purge', req).then(function (r) { UI.toast(t('z.purged', { n: (r && r.purged) || 0 })); });
      }
      function zones() {
        var el = sh.page('zones', t('s.zones'));
        var box = h('div'), zoneSel = h('select.select.select--sm', h('option', { value: '' }, t('z.anyzone')));
        var urls = h('textarea.textarea.textarea--code', { rows: 4, spellcheck: 'false', placeholder: 'https://example.com/page' });
        var tags = h('textarea.textarea.textarea--code', { rows: 3, spellcheck: 'false' });
        var all = h('input', { type: 'checkbox' });
        var go = UI.btn(t('z.purge'), 'trash', function () {
          var lines = function (ta) { return ta.value.split('\n').map(function (x) { return x.trim(); }).filter(Boolean); };
          var req = { zone: zoneSel.value, urls: lines(urls), tags: lines(tags), all: all.checked };
          if (!req.urls.length && !req.tags.length && !req.all) { UI.toast(t('z.need'), 'error'); return; }
          (req.all ? UI.confirm(t('z.all.q', { zone: req.zone || t('z.every') }), t('z.purge'), true) : Promise.resolve(true)).then(function (ok) {
            if (ok) UI.busy(go, purge(req).then(load)).catch(UI.fail);
          });
        }, 'danger');
        var zonesCard = UI.card(t('s.zones'), box, UI.btn(t('refresh'), 'refresh', function () { load(); }, 'ghost sm'), true);
        var purgeCard = UI.card(t('z.purge'), h('div.form', UI.field(t('z.zone'), zoneSel), UI.field(t('z.urls'), urls), UI.field(t('z.tags'), tags),
          h('label.check', all, h('span', t('z.all'))), h('div.btn-row', go)));
        // The routes with the cache middleware are edited here too (I245). / 带 cache 中间件的路由也在此编辑（I245）。
        var C = FitConfig.with(UI);
        places(C);
        C.page(el, sh, function (body) {
          body.appendChild(zonesCard);
          body.appendChild(purgeCard);
          body.appendChild(UI.card(t('z.routes'), h('div.stack', h('div.muted.small', t('z.routes.note')), C.routes({
            key: 'cache', filter: isCached, addLabel: t('r.add'), empty: t('z.routes.none'),
            make: function () {
              var ups = C.draft.upstreams || [];
              return { handler: { module: 'proxy', params: ups.length && ups[0].name ? { upstream: ups[0].name } : {} },
                middleware: [{ module: 'cache', params: { zone: 'default' } }] };
            },
            chips: function (r) { return routeChips(UI, r); }
          })), null, true));
        }, { members: ['routes'], rawNote: t('r.raw.note') });
        function load() {
          return UI.api('GET', '/api/cache').then(function (zs) {
            zs = zs || [];
            var cur = zoneSel.value;
            UI.mount(zoneSel, h('option', { value: '' }, t('z.anyzone')), zs.map(function (z) { return h('option', { value: z.zone, selected: z.zone === cur }, z.zone); }));
            UI.mount(box, UI.table([
              { label: t('z.zone'), render: function (z) { return h('b', z.zone); } },
              { label: t('z.keys'), cls: 'num', render: function (z) { return z.keys; } },
              { label: t('z.bytes'), cls: 'num', render: function (z) { return bytes(z.bytes); } },
              { label: t('z.disk'), cls: 'num', render: function (z) { return z.disk_entries || '—'; } },
              { label: t('z.diskbytes'), cls: 'num', render: function (z) { return z.disk_bytes ? bytes(z.disk_bytes) : '—'; } },
              { label: t('z.path'), render: function (z) { return z.disk_path ? h('code.small', z.disk_path) : '—'; } },
              { label: '', cls: 'actions', render: function (z) {
                var b = UI.btn(t('z.purgeall'), 'trash', function () {
                  UI.confirm(t('z.all.q', { zone: z.zone }), t('z.purge'), true).then(function (ok) {
                    if (ok) UI.busy(b, purge({ zone: z.zone, all: true }).then(load)).catch(UI.fail);
                  });
                }, 'ghost sm');
                return b;
              } }
            ], zs, { empty: t('z.none') }));
          }).catch(UI.fail);
        }
        load();
        UI.every(5000, load);
      }
      // general edits the cache member: the defaults of every zone (max_size, default_ttl and lru), which the cache
      // middleware's own params fill in. / general 编辑配置的 cache 成员：各缓存区的默认值（max_size、default_ttl 与 lru），
      // 缓存中间件未写的参数取它。
      function general() {
        edit(UI, sh, 'general', t('s.cache.general'), function (body) {
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('s.cache.general.note')));
          body.appendChild(FitConfig.with(UI).section('cache', { noDoc: true }));
        }, members(['cache']));
      }
      return { routes: { 'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.cache'); },
        'general': general, 'zones': zones } };
    }
  });

  // ---- System: General config, the config's members and the pages about the config / 系统：通用配置，配置的各成员及关于配置的页面 ----
  // LINKS are pages of their own modules, linked here in this order: JSON, the consistency check and the config history
  // below the config's sources, then Import / Export, the other members, and the logs. Those modules are hidden: their
  // pages are reached here, their URLs unchanged. / LINKS 是各自模块的页面，按此顺序链接到这里：配置来源下方的 JSON、一致性
  // 检查与配置历史，然后是导入/导出、其他成员与日志。那些模块是 hidden 的：其页面从这里进入，URL 不变。
  var LINKS = [
    { label: 'm.json', href: '#/sys.json/json', icon: 'code' },
    { label: 'm.check', href: '#/sys.check/check', icon: 'check' },
    { label: 'm.versions', href: '#/sys.versions/versions', icon: 'history' },
    { id: 'transfer', icon: 'swap', label: 'cf.ie.page' },
    { id: 'other', icon: 'cube', label: 's.other' },
    { label: 'm.logs', href: '#/sys.logs/logs', icon: 'log' }
  ];
  WB.module({
    id: 'sys.config', server: 'admin', group: 'system', order: 1, icon: 'settings', label: 'm.config', words: WORDS,
    nav: SYS.map(function (s) { return { id: s, icon: SYS_ICONS[s], label: 's.' + s }; }).concat(LINKS),
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      var routes = {};
      SYS.forEach(function (name) {
        routes[name] = function () {
          edit(UI, sh, name, t('s.' + name), function (body) {
            if (ROLES[name]) {
              body.appendChild(h('div.callout.callout--warn', UI.icon('info'), ' ', t('role.note')));
            }
            if (name === 'pprof') body.appendChild(h('div.callout', UI.icon('info'), ' ', t('pprof.note')));
            body.appendChild(FitConfig.with(UI).section(name));
          }, members([name]));
        };
      });
      routes.other = function () {
        edit(UI, sh, 'other', t('s.other'), function (body) {
          var C = FitConfig.with(UI);
          var rest = restMembers(C);
          if (!rest.length) { body.appendChild(UI.empty(t('other.none'))); return; }
          rest.forEach(function (s) { body.appendChild(h('h3', { style: { margin: '8px 0 0' } }, h('code', s))); body.appendChild(C.section(s)); });
        }, { members: function () { return restMembers(FitConfig.with(UI)); } });
      };
      // transfer: the whole config to a file and back; each page with format tabs does the same for its part.
      // transfer：整个配置导出为文件或从文件导入；带格式标签的页面对其部分做同样的事。
      routes.transfer = function () {
        edit(UI, sh, 'transfer', t('cf.ie.page'), function (body) {
          var C = FitConfig.with(UI);
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('cf.ie.page.note')));
          body.appendChild(UI.card(t('cf.ie.export.title', { what: t('cf.ie.whole') }), h('div.stack',
            h('div.small.muted', t('cf.ie.export.note')), h('div.small.muted', t('cf.ie.formats')),
            h('div.btn-row', UI.btn(t('cf.ie.export'), 'download', function () { C.exportDialog([], 'yaml'); }, 'primary')))));
          body.appendChild(UI.card(t('cf.ie.import.title', { what: t('cf.ie.whole') }), h('div.stack',
            h('div.callout.callout--warn', UI.icon('alert'), ' ', t('cf.ie.warn.whole')),
            h('div.btn-row', UI.btn(t('cf.ie.import'), 'upload', function () { C.importDialog([]); }, 'danger')))));
        });
      };
      return { routes: routes };
    }
  });

  // ---- System: the config as JSON / 系统：JSON 配置 ----
  WB.module({
    id: 'sys.json', server: 'admin', group: 'system', order: 2, icon: 'code', label: 'm.json', words: WORDS, hidden: true,
    nav: [{ id: 'json', icon: 'code', label: 'm.json' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      var tab = 'draft';
      function draftTab(body, C) {
        var ta = h('textarea.textarea.textarea--code.cf-raw', { spellcheck: 'false', 'aria-label': t('s.json') });
        var err = h('div.callout.callout--danger', { hidden: true });
        ta.value = C.rawText != null ? C.rawText : JSON.stringify(C.draft, null, 2);
        function parse() {
          try {
            var v = JSON.parse(ta.value);
            if (!v || typeof v !== 'object' || Array.isArray(v)) throw new Error('not an object');
            C.draft = v;
            C.setRaw(ta.value, null);
            err.hidden = true;
          } catch (e) {
            C.setRaw(ta.value, e.message);
            err.textContent = t('j.bad', { e: e.message });
            err.hidden = false;
          }
          C.changed();
        }
        if (C.rawText != null) { try { JSON.parse(ta.value); } catch (e) { err.textContent = t('j.bad', { e: e.message }); err.hidden = false; } }
        ta.addEventListener('input', parse);
        // A .json file dropped on the editor replaces its text, as Open file does. / 拖到编辑器上的 .json 文件替换其文本，同“打开文件”。
        var taWrap = UI.dropOn(h('div', ta), '.json,application/json', function (fl) { fl[0].text().then(function (x) { ta.value = x; parse(); }); }, t('j.drop'));
        var file = h('input', { type: 'file', accept: '.json,application/json', hidden: true, onchange: function () {
          var f = file.files[0];
          if (!f) return;
          f.text().then(function (x) { ta.value = x; parse(); file.value = ''; });
        } });
        var tools = h('div.btn-row', file,
          UI.btn(t('j.format'), 'code', function () { if (C.rawText == null) { ta.value = JSON.stringify(C.draft, null, 2); } }, 'ghost sm'),
          UI.btn(t('copy'), 'copy', function () { UI.copy(ta.value); }, 'ghost sm'),
          UI.btn(t('j.import'), 'upload', function () { file.click(); }, 'ghost sm'),
          UI.btn(t('j.export'), 'download', function () {
            var a = h('a', { href: URL.createObjectURL(new Blob([ta.value], { type: 'application/json' })), download: 'fit-config-' + (C.version || 'draft') + '.json' });
            document.body.appendChild(a); a.click(); a.remove();
            setTimeout(function () { URL.revokeObjectURL(a.href); }, 1000);
          }, 'ghost sm'));
        body.appendChild(h('div.callout', UI.icon('info'), ' ', t('j.note')));
        body.appendChild(UI.card(t('s.json'), h('div.stack', err, taWrap), tools));
      }
      function effectiveTab(body) {
        var box = h('div.stack', h('div.muted', t('loading')));
        body.appendChild(h('div.callout', UI.icon('info'), ' ', t('j.eff.note')));
        body.appendChild(box);
        UI.api('GET', '/api/config/effective').then(function (e) {
          UI.mount(box,
            UI.card(t('j.precedence'), h('div.btn-row', (e.precedence || []).map(function (p, i) { return [i ? h('span.muted', '›') : null, UI.badge(p, i ? '' : 'primary')]; }))),
            UI.card(t('j.sources'), UI.table([
              { label: t('j.path'), render: function (s) { return h('code.small', s.path); } },
              { label: t('j.source'), render: function (s) { return UI.badge(s.source); } },
              { label: '', render: function (s) { return s.from ? h('code.small.muted', s.from) : ''; } }
            ], e.sources || []), null, true),
            UI.card(t('j.effective') + ' · ' + t('v.version') + ' ' + e.version, h('pre.cf-pre', JSON.stringify(e.config, null, 2)),
              UI.btn(t('copy'), 'copy', function () { UI.copy(JSON.stringify(e.config, null, 2)); }, 'ghost sm')));
        }).catch(function (e) { UI.mount(box, h('div.callout.callout--danger', e.message)); });
      }
      return {
        routes: {
          'json': function () {
            edit(UI, sh, 'json', t('s.json'), function (body) {
              var C = FitConfig.with(UI);
              body.appendChild(UI.tabs([['draft', t('j.draft')], ['effective', t('j.effective')]], tab, function (k) { tab = k; C.redraw(); }));
              if (tab === 'draft') draftTab(body, C); else effectiveTab(body);
            });
          }
        }
      };
    }
  });

  // ---- System: the config's history / 系统：配置历史 ----
  WB.module({
    id: 'sys.versions', server: 'admin', group: 'system', order: 3, icon: 'history', label: 'm.versions', words: WORDS, hidden: true,
    nav: [{ id: 'versions', icon: 'history', label: 'm.versions' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      function bytes(n) { return n < 1024 ? n + ' B' : (n / 1024).toFixed(1) + ' KiB'; }
      // label names a version as the table, the dialog and the prompts do: v<number>-<hash>. / 版本名与表格、对话框与提示一致。
      function label(v) { return FitConfig.versionLabel(v); }
      function rollback(ver, after) {
        var C = FitConfig.with(UI), n = ver.version, shown = label(ver);
        return (C.dirty ? UI.confirm(t('v.dirty.q'), t('v.rollback'), true) : Promise.resolve(true)).then(function (ok) {
          if (!ok) return false;
          // The person confirms what the rollback changes, listed against the running config. / 用户确认回滚相对运行中配置的变更。
          return Promise.all([UI.api('GET', '/api/versions/' + encodeURIComponent(n)), UI.api('GET', '/api/config')]).then(function (r) {
            return UI.review({ what: t('v.review', { v: shown }), before: r[1], after: r[0] });
          });
        }).then(function (ok) {
          if (!ok) return false;
          return C.rollback(n).then(function (res) { UI.toast(t('v.done', { v: shown, new: label(res) })); if (after) after(); });
        });
      }
      function view(ver, running, after) {
        UI.raw('GET', '/api/versions/' + encodeURIComponent(ver.version)).then(function (r) {
          return r.text().then(function (x) {
            if (!r.ok) { var j = {}; try { j = JSON.parse(x); } catch (e) { /* text / 文本 */ } throw new Error(j.error || r.status + ' ' + r.statusText); }
            var pretty = x;
            try { pretty = JSON.stringify(JSON.parse(x), null, 2); } catch (e) { /* as written / 原样 */ }
            var actions = [{ label: t('copy'), onclick: function () { UI.copy(pretty); return false; } }];
            if (!running) actions.push({ label: t('v.rollback'), kind: 'danger', onclick: function () { return rollback(ver, after); } });
            actions.push({ label: t('close') });
            UI.modal({ title: t('v.title', { v: label(ver) }), wide: true, body: h('pre.cf-pre', pretty), actions: actions });
          });
        }).catch(UI.fail);
      }
      function page() {
        var el = sh.page('versions', t('s.versions'));
        var C = FitConfig.with(UI);
        places(C);
        C.page(el, sh, function (body) {
          var box = h('div', h('div.muted', t('loading')));
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('v.note')));
          body.appendChild(UI.card(t('s.versions'), box, UI.btn(t('refresh'), 'refresh', function () { load(); }, 'ghost sm'), true));
          function load() {
            UI.api('GET', '/api/versions').then(function (vs) {
              var list = (vs.versions || []).slice().reverse();
              UI.mount(box, UI.table([
                { label: t('v.version'), render: function (v) { return h('span', h('b', label(v)), v.version === vs.current ? [' ', UI.badge(t('v.running'), 'ok', true)] : null); } },
                { label: t('v.applied'), render: function (v) { var s = Date.parse(v.applied) / 1000; return h('span', UI.fmtTime(s), ' ', h('span.muted.small', UI.ago(s))); } },
                { label: t('v.source'), render: function (v) { return UI.badge(v.source); } },
                { label: t('v.size'), cls: 'num', render: function (v) { return bytes(v.bytes); } },
                { label: t('v.etag'), render: function (v) { return h('code.small', v.etag); } },
                { label: '', cls: 'actions', render: function (v) {
                  var running = v.version === vs.current;
                  var b = running ? null : UI.btn(t('v.rollback'), 'undo', function () { UI.busy(b, rollback(v, load)).catch(UI.fail); }, 'ghost sm');
                  return h('span.btn-row', { style: { justifyContent: 'flex-end' } }, UI.btn(t('v.view'), 'log', function () { view(v, running, load); }, 'ghost sm'), b);
                } }
              ], list));
            }).catch(UI.fail);
          }
          load();
        });
      }
      return { routes: { 'versions': page } };
    }
  });
})();
