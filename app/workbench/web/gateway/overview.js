// The gateway's overview: what fit runs now, read only, from the Admin API's GET endpoints (/status,
// /config/effective, /versions), as blocks in the order of the menu's own entries: one block for the listeners — each
// port once, with its features, type, bound address and notes — then the hosts (the engine's and the config's), the
// config's sources and versions, one block for every configured feature module of the Features section (reverse and
// forward proxy, layer 4, TLS and its certificates, cache, streaming, media auth, the media library, WebRTC, the
// tunnel's and the LLM's roles, WebDAV, BitTorrent and sync), and the assistant. Each block is the format the page had:
// a card of tables. A module that is not configured has no block. Ask AI (I128): an upstream with backends down, and a spike of the error counters between two refreshes
// (requests failed on an upstream, connections refused, reloads failed), have a button that asks the skill diagnose
// about it; a spike stays listed for a minute.
//
// 网关概览：当前运行状态，只读，来自 Admin API 的 GET 接口（/status、/config/effective、/versions），按左侧菜单的顺序分块：
// 监听一块——每个端口一次，含其功能、类型、实际绑定地址与说明；然后是 Host（引擎的与配置的）、配置来源与配置版本、每个已配置的
// 功能模块一块（反向与正向代理、四层、TLS 及其证书、缓存、流媒体、媒体认证、媒体库、WebRTC、隧道与 LLM 各角色、WebDAV、
// BitTorrent、数据同步），以及 AI 助手。块内格式与原概览相同：卡片与表格。未配置的模块不出现。
// 依赖 ui.js、workbench.js 与 config.js（证书表）。
// “问 AI”（I128）：有后端不可用的上游，以及两次刷新之间错误计数的突增（上游的失败请求、被拒绝的连接、失败的重载）都有按钮，
// 以技能 diagnose 诊断它；突增在列表中保留一分钟。
(function () {
  'use strict';

  // [key, en, zh] / [键, 英文, 中文]
  var WORDS = [
    ['mod.label', 'Overview', '概览'],
    ['t.version', 'Config version', '配置版本'], ['t.version.sub', '{source}, {ago}', '{source}，{ago}'],
    ['t.reloads', 'Reloads', '重载'], ['t.reloads.sub', '{n} failed', '{n} 次失败'],
    ['t.conns', 'Open connections', '当前连接'], ['t.conns.sub', '{n} refused', '{n} 个被拒绝'],
    ['t.routes', 'Routes', '路由'], ['t.routes.sub', '{n} layer 4 services', '{n} 个四层服务'],
    ['t.backends', 'Backends up', '可用后端'], ['t.backends.sub', '{n} upstreams', '{n} 个上游'],
    ['t.certs', 'Certificates', '证书'], ['t.certs.soon', '{n} expire within 14 days', '{n} 个将在 14 天内过期'],
    ['t.certs.ok', 'none expire within 14 days', '14 天内无过期'],
    // the blocks / 分块
    ['sec.listeners', 'Listeners', '监听'], ['sec.hosts', 'Hosts', 'Host'], ['sec.assistant', 'Assistant', 'AI 助手'],
    ['as.on', 'On', '已开启'], ['as.off', 'Off', '已关闭'], ['as.store', 'kept in the store', '保存在 store'],
    ['as.config', 'from the config file', '来自配置文件'], ['as.providers', '{n} provider(s)', '{n} 个提供方'],
    ['as.none', 'No assistant is built into this fit.', '本构建没有助手。'], ['as.open', 'Settings', '设置'],
    ['as.quick', 'Answer chats and run tools', '回答对话并运行工具'], ['as.noStore', 'The switch needs admin.store.', '开关需要 admin.store。'],
    ['as.noModel', 'Add a provider and a model before turning it on.', '开启前请先添加提供方与模型。'],
    ['as.onDone', 'The assistant is on.', '助手已开启。'], ['as.offDone', 'The assistant is off.', '助手已关闭。'],
    // the engine / 引擎
    ['en.port', 'Port', '端口'], ['en.address', 'Address', '地址'], ['en.protocols', 'Protocols', '协议'],
    ['en.features', 'Features', '功能'], ['en.none', 'No engine port is served.', '没有提供引擎端口。'],
    ['en.routes', '{label} ({n})', '{label}（{n}）'], ['en.services', '{n} L4 services', '{n} 个四层服务'],
    ['en.certs', '{n} certificates', '{n} 张证书'], ['en.acme', '{n} ACME names', '{n} 个 ACME 名称'],
    ['en.socks', 'SOCKS', 'SOCKS'], ['en.auto', 'automatic HTTPS', '自动 HTTPS'], ['en.redirect', 'redirects to HTTPS', '重定向到 HTTPS'],
    ['en.gen', 'generated', '自动生成'], ['en.conf', 'configured', '已配置'],
    // the handler of a route, as the Engine menu words its features / 路由的处理器，与引擎菜单的功能同名
    ['hm.proxy', 'Reverse proxy routes', '反向代理路由'], ['hm.forward_proxy', 'Forward proxy routes', '正向代理路由'],
    ['hm.static', 'Static files', '静态文件'], ['hm.respond', 'Respond', '直接应答'], ['hm.fastcgi', 'FastCGI', 'FastCGI'],
    ['hm.media_tokens', 'Media tokens', '媒体令牌'], ['hm.media_pages', 'Media pages', '媒体页面'], ['hm.websockify', 'WebSocket to TCP', 'WebSocket 转 TCP'],
    ['hm.hls', 'HLS routes', 'HLS 路由'], ['hm.httpflv', 'HTTP-FLV routes', 'HTTP-FLV 路由'],
    ['hm.stream_whip', 'WHIP publish routes', 'WHIP 推流路由'], ['hm.stream_whep', 'WHEP play routes', 'WHEP 播放路由'],
    ['hm.whip', 'WHIP routes', 'WHIP 路由'], ['hm.whep', 'WHEP routes', 'WHEP 路由'], ['hm.webrtc_proxy', 'WebRTC proxy routes', 'WebRTC 代理路由'],
    ['hm.vod', 'VOD routes', '点播路由'], ['hm.webdav', 'WebDAV', 'WebDAV'], ['hm.sync_ingest', 'Sync ingest', '同步接入'],
    ['hm.bt_tracker', 'BitTorrent tracker', 'BitTorrent tracker'], ['hm.bt_publish', 'BitTorrent publish', 'BitTorrent 发布'],
    ['hm.bt_stream', 'BitTorrent stream', 'BitTorrent 串流'],
    // listeners / 监听
    ['listeners', 'Listeners', '监听'], ['name', 'Name', '名称'], ['address', 'Address', '地址'], ['protocols', 'Protocols', '协议'],
    ['l.notes', 'Notes', '说明'],
    ['l.acme', 'ACME: {names}', 'ACME：{names}'], ['l.empty', 'Empty tls: the routes\' and hosts\' names get ACME certificates.', 'tls 为空：为其路由与 host 的名称获取 ACME 证书。'],
    ['l.plain', 'Plain HTTP: no tls.', '明文 HTTP：未设 tls。'], ['l.bound', 'bound {address}', '实际绑定 {address}'],
    ['l.redirect', 'Redirects to HTTPS and answers ACME HTTP-01.', '重定向到 HTTPS，并应答 ACME HTTP-01。'],
    // hosts / Host
    ['h.host', 'Host', '主机'], ['h.type', 'Type', '类型'], ['h.listeners', 'Listeners', '监听'],
    ['h.source', 'Source', '来源'], ['h.note', 'Note', '备注'], ['h.engine', 'Engine', '引擎'], ['h.configured', 'Configured', '配置'],
    ['h.route', 'Route', '路由'], ['h.acme', 'ACME', 'ACME'], ['h.auto', 'Automatic HTTPS', '默认 HTTPS'],
    ['h.l4', 'L4 service', '四层服务'], ['h.hosts', 'hosts member', 'hosts 成员'],
    ['h.none', 'No host is served or configured.', '没有提供服务或配置的主机。'],
    // the config's sources and versions / 配置来源与版本
    ['sources', 'Sources', '配置来源'], ['source', 'Source', '来源'], ['upstreams', 'Upstreams', '上游'], ['services', 'Services', '四层服务'],
    ['routes', 'Routes', '路由'], ['shadowed', 'Shadowed', '被遮蔽'], ['element', 'Element', '元素'], ['by', 'Kept from', '保留自'],
    ['shadowed.note', 'Elements providers provided that the config leaves out, because a source before them took their names.',
      '配置来源提供、但因名称已被更靠前的来源占用而未采用的元素。'],
    ['versions', 'Recent versions', '最近版本'], ['all.versions', 'All versions', '全部版本'], ['running', 'running', '运行中'],
    ['applied', 'Applied', '应用时间'], ['version', 'Version', '版本'], ['updated', 'Updated {time}', '更新于 {time}'],
    ['auto', 'Auto refresh', '自动刷新'], ['edit', 'Edit', '编辑'],
    // the feature blocks / 功能分块
    ['match', 'Match', '匹配'], ['middleware', 'Middleware', '中间件'], ['handler', 'Handler', '处理器'], ['everything', 'everything', '全部请求'],
    ['all', 'all', '全部'], ['priority', 'priority {n}', '优先级 {n}'], ['no.routes', 'No routes.', '没有路由。'],
    ['upstream', 'Upstream', '上游'], ['server_names', 'Server names', '服务器名'], ['proxy_protocol', 'PROXY protocol', 'PROXY 协议'],
    ['no.services', 'No layer 4 services.', '没有四层服务。'],
    ['health', 'Upstream health', '上游健康状态'], ['backend', 'Backend', '后端'], ['state', 'State', '状态'],
    ['inflight', 'In flight', '在途'], ['succeeded', 'Succeeded', '成功'], ['failed', 'Failed', '失败'],
    ['up', 'up', '可用'], ['down.probe', 'down (health check)', '不可用（健康检查）'], ['down.fail', 'down (failures)', '不可用（失败过多）'],
    ['u.up', '{up} / {all} up', '{up} / {all} 可用'], ['u.inflight', '{n} in flight', '在途 {n}'], ['no.upstreams', 'No upstreams.', '没有上游。'],
    ['certs', 'Certificates', '证书'], ['filter', 'Filter', '筛选'],
    ['b.reverse', 'Reverse proxy routes', '反向代理路由'], ['b.forward', 'Forward proxy routes', '正向代理路由'],
    ['b.services', 'Layer 4 services', '四层服务'], ['b.certs', 'Certificates', '证书'], ['b.acme', 'ACME names', 'ACME 名称'],
    ['b.zones', 'Cache zones', '缓存区'], ['b.routes_n', 'Routes', '路由'],
    ['b.kind', 'Kind', '类型'], ['b.name', 'Name', '名称'], ['b.detail', 'Detail', '详情'], ['b.reference', 'Ref', '引用'],
    ['b.channel', 'Channel', '频道'], ['b.push', 'Push', '推流目标'], ['b.ingest', 'Ingest', '接入'], ['b.port', 'Port', '端口'],
    ['b.policy', 'Policy', '策略'], ['b.tokens', '{n} tokens', '{n} 个令牌'], ['b.users', '{n} users', '{n} 个用户'],
    ['b.public', 'public: {list}', '公开：{list}'], ['b.library', 'Library', '媒体库'], ['b.roots', 'Roots', '根目录'],
    ['b.role', 'Role', '角色'], ['b.listen', 'Listen', '监听'], ['b.peers', 'Peers', '对端'], ['b.services_n', 'Services', '服务'],
    ['b.forwards', 'Forwards', '转发'], ['b.upstreams_n', 'Upstreams', '上游'], ['b.models', 'Models', '模型'],
    ['b.hub', 'Hub', 'Hub'], ['b.node', 'Node', 'Node'], ['b.proxy', 'Proxy', 'Proxy'], ['b.turn', 'TURN', 'TURN'],
    ['b.media', 'Media', '媒体'], ['b.webrtc_proxy', 'WebRTC proxy', 'WebRTC 代理'],
    ['b.share', 'Share', '共享'], ['b.root', 'Root', '根目录'], ['b.readonly', 'read only', '只读'],
    ['b.client', 'Client', '客户端'], ['b.tracker', 'Tracker', 'Tracker'], ['b.publish', 'Published', '已发布'], ['b.allow', '{n} info hashes', '{n} 个 info hash'],
    ['b.pipeline', 'Pipeline', '管道'], ['b.src', 'Source', '来源'], ['b.sinks', 'Sinks', '写入'],
    // Ask AI (I128): spikes, and what is asked of the assistant / “问 AI”：突增，以及向助手提的问题
    ['sp.failed', '{n} more requests failed on the upstream {name} in {s}s', '{s} 秒内上游 {name} 又有 {n} 个请求失败'],
    ['sp.refused', '{n} more connections were refused in {s}s', '{s} 秒内又有 {n} 个连接被拒绝'],
    ['sp.reloads', '{n} more config reloads failed in {s}s', '{s} 秒内又有 {n} 次配置重载失败'],
    ['ask.up', 'The upstream {name} has {down} of {all} backends down. Why, and what should I fix?',
      '上游 {name} 的 {all} 个后端中有 {down} 个不可用。原因是什么？应该修复什么？'],
    ['ask.spike', 'Diagnose this spike: {what}. What caused it, and what should I fix?', '诊断这次突增：{what}。原因是什么？应该修复什么？']
  ];

  WB.module({
    id: 'gw.overview', server: 'admin', group: 'gateway', order: 1, icon: 'dashboard', label: 'mod.label', words: WORDS,
    nav: [{ id: 'overview', icon: 'dashboard', label: 'mod.label' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      var auto = true;

      // ---- Ask AI (I128) / 问 AI ----
      function askOf(spec) { return window.FitAI && FitAI.askButton ? FitAI.askButton(spec, { label: false }) : null; }
      // routesTo is the names of the routes proxying to upstream name. / 代理到上游 name 的路由名称。
      function routesTo(cfg, name) {
        return (cfg.routes || []).filter(function (r) {
          var p = r && r.handler && r.handler.params;
          return p && p.upstream === name;
        }).map(function (r) { return r.name; }).filter(Boolean);
      }
      function backends(u) {
        return (u.backends || []).map(function (b) { return { address: b.address, up: b.up, probed_down: b.probed_down, in_flight: b.in_flight, succeeded: b.succeeded, failed: b.failed }; });
      }
      function upAsk(u, n, cfg) {
        return function () {
          var names = routesTo(cfg, u.name);
          return { skill: 'diagnose', message: t('ask.up', { name: u.name, down: (u.backends || []).length - n, all: (u.backends || []).length }),
            inputs: { route: names.join(', ') },
            selection: { upstream: { name: u.name, in_flight: u.in_flight, backends: backends(u) }, routes: names } };
        };
      }
      // A spike is an error counter that rose between two refreshes: {key, text, at, ask}, kept SPIKE_MS.
      // 突增是两次刷新之间增加的错误计数：{key, text, at, ask}，保留 SPIKE_MS。
      var SPIKE_MS = 60000, prev = null, spikes = {};
      function counters(st) {
        var c = { refused: (st.connections || {}).refused || 0, reloads: (st.reloads || {}).failed || 0, failed: {}, at: Date.now() };
        (st.upstreams || []).forEach(function (u) { c.failed[u.name] = (u.backends || []).reduce(function (a, b) { return a + (b.failed || 0); }, 0); });
        return c;
      }
      // spot compares st with the refresh before and records the counters that rose. / 与上次刷新比较，记录增加的计数。
      function spot(st, cfg) {
        var now = counters(st), secs = prev ? Math.max(1, Math.round((now.at - prev.at) / 1000)) : 0;
        function add(key, what, sel) {
          var spec = function () {
            return { skill: 'diagnose', message: t('ask.spike', { what: what }), inputs: sel.route ? { route: sel.route } : null,
              selection: { spike: sel, what: what, at: new Date(now.at).toISOString() } };
          };
          spikes[key] = { text: what, at: now.at, ask: spec };
        }
        if (prev) {
          if (now.refused > prev.refused) add('refused', t('sp.refused', { n: now.refused - prev.refused, s: secs }), { counter: 'connections.refused', delta: now.refused - prev.refused, seconds: secs, total: now.refused });
          if (now.reloads > prev.reloads) add('reloads', t('sp.reloads', { n: now.reloads - prev.reloads, s: secs }), { counter: 'reloads.failed', delta: now.reloads - prev.reloads, seconds: secs, total: now.reloads });
          (st.upstreams || []).forEach(function (u) {
            var a = now.failed[u.name], b = prev.failed[u.name];
            if (b == null || a <= b) return;
            add('u:' + u.name, t('sp.failed', { n: a - b, name: u.name, s: secs }), { counter: 'upstream.failed', upstream: u.name, delta: a - b, seconds: secs,
              total: a, backends: backends(u), route: routesTo(cfg, u.name).join(', ') });
          });
        }
        prev = now;
        Object.keys(spikes).forEach(function (k) { if (now.at - spikes[k].at > SPIKE_MS) delete spikes[k]; });
      }

      // ---- helpers / 辅助 ----
      function sec(unix) { return Date.parse(unix) / 1000; }
      function sourcesByPath(e) {
        var m = {};
        (e.sources || []).forEach(function (s) { m[s.path] = s.source; });
        return m;
      }
      function matchSummary(m) {
        if (!m) return h('span.muted.small', t('everything'));
        var out = [];
        function add(label, values) {
          if (!values || !values.length) return;
          out.push(h('div.small', h('span.muted', label + ' '), values.map(function (v) { return [h('code', v), ' ']; })));
        }
        add('host', m.host); add('path', m.path); add('path_regexp', m.path_regexp); add('method', m.method);
        Object.keys(m.header || {}).forEach(function (k) { add('header ' + k, m.header[k].length ? m.header[k] : ['(present)']); });
        Object.keys(m.query || {}).forEach(function (k) { add('query ' + k, m.query[k].length ? m.query[k] : ['(present)']); });
        add('remote_ip', m.remote_ip);
        if (m.expr) add('expr', [m.expr]);
        return out.length ? out : h('span.muted.small', t('everything'));
      }
      function list(values) { return values && values.length ? values.map(function (v) { return UI.badge(v); }) : h('span.muted.small', t('all')); }
      function listenersOf(r) { return r && r.listeners && r.listeners.length ? r.listeners.join(', ') : t('all'); }
      function caption(s) { return h('div.muted.small', { style: { margin: '0 0 4px' } }, s); }
      function pageLink(href, icon, label) { return h('a.btn.btn--ghost.btn--sm', { href: href }, UI.icon(icon), label); }
      function vlabel(v) {
        if (FitConfig.versionLabel) return FitConfig.versionLabel(v);
        return 'v' + (v && v.version != null ? v.version : '');
      }
      // routesTable is a block's routes: name, listeners, match, handler and source, as the page's was.
      // routesTable 为分块中的路由表：名称、监听、匹配、处理器与来源。
      function routesTable(routes, srcs) {
        return UI.table([
          { label: t('name'), render: function (r) { return h('div', r.name ? h('b', r.name) : h('span.muted', '#' + r._i), r.priority ? h('div.muted.small', t('priority', { n: r.priority })) : null); } },
          { label: t('listeners'), render: function (r) { return list(r.listeners); } },
          { label: t('match'), render: function (r) { return matchSummary(r.match); } },
          { label: t('handler'), render: function (r) {
            var hd = r.handler || {}, p = hd.params || {};
            return h('div', h('code', hd.module || '?'), p.upstream ? h('div.muted.small', '→ ' + p.upstream) : null);
          } },
          { label: t('source'), render: function (r) { return UI.badge(srcs['/routes/' + r._i] || '?'); } }
        ], routes.map(function (r, i) { var o = Object.create(r); o._i = r._i != null ? r._i : i; return o; }), { empty: t('no.routes') });
      }
      function withIndex(list) { return list.map(function (x, i) { var o = Object.create(x); o._i = i; return o; }); }

      // ---- the engine / 引擎 ----
      // serves reports whether a route or a service serves the listener name, as engine.js has it: it serves every
      // listener when it names none. / serves 与 engine.js 相同：未写监听时服务全部监听。
      function serves(x, name) { return !x || !x.listeners || !x.listeners.length || x.listeners.indexOf(name) >= 0; }
      function protocolsOf(l) {
        if (l && l.protocols && l.protocols.length) return l.protocols.slice();
        return l && l.tls ? ['http/1.1', 'h2'] : ['http/1.1'];
      }
      // autoName and autoNames are HTTPS by default's names, as config/autohttps.go has them: a name of two labels or
      // more, not a wildcard, an IP address or a name only a private network resolves, lower case and once.
      // autoName 与 autoNames 即自动 HTTPS 的名称，与 config/autohttps.go 相同：两个标签以上、非通配符、非 IP、非仅私有网络
      // 可解析的名称，小写且只出现一次。
      function autoName(name) {
        name = String(name || '').toLowerCase().replace(/\.$/, '');
        if (!name || name.charAt(0) === '*' || name.indexOf('.') < 0 || /^[0-9.]+$/.test(name)) return false;
        var priv = ['localhost', 'local', 'internal', 'home.arpa', 'invalid'];
        for (var i = 0; i < priv.length; i++) {
          if (name === priv[i] || name.slice(-(priv[i].length + 1)) === '.' + priv[i]) return false;
        }
        return true;
      }
      function autoNames(cfg) {
        var out = [];
        (cfg.routes || []).forEach(function (r) {
          ((r.match && r.match.host) || []).forEach(function (name) { name = String(name).toLowerCase().replace(/\.$/, ''); if (autoName(name) && out.indexOf(name) < 0) out.push(name); });
        });
        return out;
      }
      function handlerCounts(routes) {
        var by = {};
        routes.forEach(function (r) { var m = r && r.handler && r.handler.module; if (m) by[m] = (by[m] || 0) + 1; });
        return by;
      }
      function handlerLabel(m) {
        var k = 'hm.' + m, v = t(k);
        return v === k ? m : v;
      }
      // engineRows are the ports the engine serves, as the Engine menu lists them: the configured listeners, or, when
      // none is written and HTTPS by default is on, the https and http ones it makes. Each row says what the port
      // serves: its routes by handler, its layer 4 services, its certificates, SOCKS and automatic HTTPS.
      // engineRows 为引擎提供的端口，与引擎菜单一致：已配置监听，或未写监听且自动 HTTPS 开启时生成的 https 与 http。
      // 每行说明该端口提供的功能：按处理器的路由、四层服务、证书、SOCKS 与自动 HTTPS。
      function engineRows(cfg) {
        var ls = cfg.listeners || [], a = cfg.auto_https || {}, routes = cfg.routes || [], svs = cfg.services || [], out = [];
        function rowsOf(name, address, protocols, l, generated) {
          var rs = routes.filter(function (r) { return serves(r, name); });
          var by = handlerCounts(rs), feats = [];
          Object.keys(by).sort().forEach(function (m) { feats.push(t('en.routes', { label: handlerLabel(m), n: by[m] })); });
          var nsv = svs.filter(function (s) { return serves(s, name); }).length;
          if (nsv) feats.push(t('en.services', { n: nsv }));
          if (l && l.tls && (l.tls.acme || []).length) feats.push(t('en.acme', { n: l.tls.acme.length }));
          if (l && l.tls && (l.tls.certificates || []).length) feats.push(t('en.certs', { n: l.tls.certificates.length }));
          if ((l && l.socks) || protocols.indexOf('socks') >= 0) feats.push(t('en.socks'));
          if (generated) feats.push(t('en.auto'));
          return { name: name, address: address || '', protocols: protocols, generated: generated, feats: feats };
        }
        if (ls.length) {
          ls.forEach(function (l, i) {
            l = l || {};
            out.push(rowsOf(l.name || '#' + (i + 1), l.address, protocolsOf(l), l, false));
          });
          return out;
        }
        var names = autoNames(cfg);
        if (a.disable || !names.length) return out;
        out.push(rowsOf('https', ':' + (a.https_port || 443), ['http/1.1', 'h2'], { tls: { acme: names } }, true));
        if (!a.disable_redirects) out.push(rowsOf('http', ':' + (a.http_port || 80), ['http/1.1'], null, true));
        return out;
      }
      // engineTable is the one block for the engine's ports and its listeners: each port once, with the address the
      // kernel bound, its protocols and tags, the features it serves, and the listener's notes (ACME, plain HTTP,
      // redirects), so the page does not list the same ports twice. / engineTable 是引擎端口与监听的唯一一块：每个端口
      // 一次，含内核实际绑定的地址、协议与标签、提供的功能，以及监听的说明（ACME、明文 HTTP、重定向），使页面不重复列出端口。
      function engineTable(cfg, st) {
        var byName = {}, bound = {};
        listenerRows(cfg, st).forEach(function (r) { byName[r.name] = r; });
        (st.listeners || []).forEach(function (x) { if (x && x.name && !bound[x.name]) bound[x.name] = x; });
        var rows = engineRows(cfg).map(function (r) {
          var l = byName[r.name] || {}, b = bound[r.name];
          return { name: r.name, address: r.address, protocols: r.protocols, generated: r.generated, feats: r.feats,
            notes: l.notes || [], bound: b && b.address && b.address !== r.address ? b.address : '' };
        });
        // The roles' listeners too, as the Listeners page lists them: tunnel, LLM, streaming, WebRTC and BitTorrent.
        // 各角色的监听也与监听页一致列出：隧道、LLM、流媒体、WebRTC 与 BitTorrent。
        var more = window.FitListeners && FitListeners.roles ? FitListeners.roles(cfg, t) : [];
        if (window.FitListeners && FitListeners.admin) more = more.concat(FitListeners.admin(st, t));
        more.forEach(function (r) {
          rows.push({ name: r.name, address: r.address, protocols: r.protocols, role: r.type, href: r.href, feats: [], notes: [], bound: r.bound || '' });
        });
        return UI.table([
          { label: t('en.port'), render: function (r) {
            return h('div', h('b', r.name), ' ', r.role ? UI.badge(r.role, 'info') : (r.generated ? UI.badge(t('en.gen'), 'info') : UI.badge(t('en.conf'), 'ok')));
          } },
          { label: t('en.address'), render: function (r) {
            return h('span', h('code.small', r.address || '—'), r.bound ? h('div.muted.small', t('l.bound', { address: r.bound })) : null);
          } },
          { label: t('en.protocols'), render: function (r) { return (r.protocols || []).map(function (p) { return UI.badge(p); }); } },
          { label: t('en.features'), render: function (r) {
            if (r.role) return r.href ? h('a.small', { href: r.href }, t('edit')) : h('span.muted.small', '—');
            return r.feats.length ? h('span.small', r.feats.join(' · ')) : h('span.muted.small', '—');
          } },
          { label: t('l.notes'), render: function (r) {
            if (r.role) return h('span.muted.small', '—');
            return r.notes.length ? h('span.small.muted', r.notes.join('; ')) : '—';
          } }
        ], rows, { empty: t('en.none') });
      }

      // ---- the listeners / 监听 ----
      // listenerRows are what the engine serves as listeners, each with its type and what it does: the configured ones,
      // or the generated https and http ones. The bound address from /api/status is shown where it differs.
      // listenerRows 为引擎提供的监听及其类型与说明：已配置的，或自动生成的 https 与 http；实际绑定地址不同时一并显示。
      function listenerRows(cfg, st) {
        var ls = cfg.listeners || [], a = cfg.auto_https || {}, bound = {}, out = [];
        (st.listeners || []).forEach(function (x) { if (x && x.name && !bound[x.name]) bound[x.name] = x; });
        function notesOf(name, l, generated) {
          var notes = [], b = bound[name];
          if (l) {
            var tl = l.tls;
            if (!tl) notes.push(t('l.plain'));
            else if (!(tl.certificates && tl.certificates.length) && !(tl.acme && tl.acme.length) && !tl.on_demand && !a.disable) notes.push(t('l.empty'));
            else if (tl.acme && tl.acme.length) notes.push(t('l.acme', { names: tl.acme.join(', ') }));
          }
          if (generated === 'http') notes.push(t('l.redirect'));
          if (b && b.address && l && b.address !== l.address) notes.push(t('l.bound', { address: b.address }));
          return notes;
        }
        if (ls.length) {
          ls.forEach(function (l, i) {
            l = l || {};
            var name = l.name || '#' + (i + 1);
            out.push({ name: name, address: l.address || '', protocols: protocolsOf(l), generated: false, notes: notesOf(name, l) });
          });
          return out;
        }
        var names = autoNames(cfg);
        if (a.disable || !names.length) return out;
        out.push({ name: 'https', address: (bound.https && bound.https.address) || ':' + (a.https_port || 443), protocols: ['http/1.1', 'h2'], generated: 'https',
          notes: [t('l.acme', { names: names.join(', ') || '—' })] });
        if (!a.disable_redirects) out.push({ name: 'http', address: (bound.http && bound.http.address) || ':' + (a.http_port || 80), protocols: ['http/1.1'], generated: 'http', notes: [t('l.redirect')] });
        return out;
      }
      // ---- the hosts / Host ----
      // hostRows are every host name fit serves or is configured with, each once, with its type: the engine's (from the
      // routes' match, the listeners' ACME names, automatic HTTPS and the services' server names) and the config's
      // (config.hosts). Listeners and sources are joined, so a name served in two ways reads once.
      // hostRows 为 fit 提供或配置的全部主机名，各一次，并标明类型：引擎的（路由匹配、监听的 ACME 名称、自动 HTTPS 与四层
      // 服务的 server_names）与配置的（config.hosts）。监听与来源合并，因此同一主机以多种方式提供时只出现一次。
      function hostRows(cfg) {
        var by = {}, out = [];
        function add(name, type, listener, source, note) {
          name = String(name || '').trim();
          if (!name) return;
          var k = name.toLowerCase(), row = by[k];
          if (!row) { row = by[k] = { name: name, types: [], listeners: {}, sources: {}, note: note || '' }; out.push(row); }
          if (row.types.indexOf(type) < 0) row.types.push(type);
          if (listener) row.listeners[listener] = 1;
          if (source) row.sources[source] = 1;
          if (note && !row.note) row.note = note;
        }
        (cfg.hosts || []).forEach(function (x) {
          x = x || {};
          if (!x.listeners || !x.listeners.length) add(x.name, t('h.configured'), '', t('h.hosts'), x.note);
          else x.listeners.forEach(function (l) { add(x.name, t('h.configured'), l, t('h.hosts'), x.note); });
        });
        (cfg.routes || []).forEach(function (r) {
          ((r.match && r.match.host) || []).forEach(function (hn) {
            if (r.listeners && r.listeners.length) r.listeners.forEach(function (l) { add(hn, t('h.engine'), l, t('h.route')); });
            else add(hn, t('h.engine'), '', t('h.route'));
          });
        });
        (cfg.listeners || []).forEach(function (l) {
          ((l && l.tls && l.tls.acme) || []).forEach(function (hn) { add(hn, t('h.engine'), l.name, t('h.acme')); });
        });
        (cfg.services || []).forEach(function (s) {
          (s.server_names || []).forEach(function (hn) {
            if (s.listeners && s.listeners.length) s.listeners.forEach(function (l) { add(hn, t('h.engine'), l, t('h.l4')); });
            else add(hn, t('h.engine'), '', t('h.l4'));
          });
        });
        // HTTPS by default names the routes' hosts; it makes no new host names beyond them.
        out.sort(function (a, b) { return a.name.localeCompare(b.name); });
        return out.map(function (r) {
          return { name: r.name, type: r.types.join(' / '), listeners: Object.keys(r.listeners).join(', '),
            sources: Object.keys(r.sources).join(', '), note: r.note };
        });
      }
      function hostTable(cfg) {
        return UI.table([
          { label: t('h.host'), render: function (r) { return h('b', r.name); } },
          { label: t('h.type'), render: function (r) { return UI.badge(r.type, r.type.indexOf(t('h.configured')) >= 0 ? 'info' : 'ok', true); } },
          { label: t('h.listeners'), render: function (r) { return r.listeners ? h('code.small', r.listeners) : h('span.muted.small', t('all')); } },
          { label: t('h.source'), render: function (r) { return h('span.small.muted', r.sources || '—'); } },
          { label: t('h.note'), render: function (r) { return r.note ? h('span.small', r.note) : '—'; } }
        ], hostRows(cfg), { empty: t('h.none') });
      }

      // ---- the features / 功能 ----
      // featureCards are one card for every feature module in the menu's Features section, in the menu's order, when it
      // is configured: the page's own data in tables, or nothing when the module is left out of the config.
      // featureCards 为菜单“功能”分组中每个已配置模块各一张卡片，按菜单顺序：以表格列出其页面的数据；未配置则不出现。
      function featureCards(cfg, st, srcs) {
        var order = window.WB && WB.menu ? WB.menu().filter(function (m) { return m.section === 'sec.features'; }) : [];
        return order.map(function (m) {
          var fn = FEATURES[m.id];
          if (!fn) return null;
          var body = null;
          try { body = fn(cfg, st, srcs); } catch (e) { body = null; }
          return body ? UI.card(m.label, body, null, true) : null;
        }).filter(Boolean);
      }

      var FEATURES = {
        // Reverse proxy: its routes and its upstreams' health. / 反向代理：路由与上游健康状态。
        'gw.reverse': function (cfg, st, srcs) {
          var routes = withIndex((cfg.routes || []).filter(function (r) { return r.handler && r.handler.module === 'proxy'; }));
          var ups = cfg.upstreams || [], health = {};
          (st.upstreams || []).forEach(function (u) { health[u.name] = u; });
          if (!routes.length && !ups.length) return null;
          var parts = [];
          if (routes.length) parts.push(caption(t('b.reverse')), routesTable(routes, srcs));
          if (ups.length) {
            parts.push(caption(t('b.upstreams_n')), UI.table([
              { label: t('upstream'), render: function (u) { return h('b', u.name); } },
              { label: t('address'), render: function (u) { return (u.addresses || []).length ? (u.addresses || []).map(function (a) { return [h('code.small', a), ' ']; }) : h('span.muted.small', '—'); } },
              { label: t('state'), render: function (u) {
                var x = health[u.name], all = x ? x.backends.length : (u.addresses || []).length;
                var up = x ? x.backends.filter(function (b) { return b.up; }).length : all;
                return h('span', UI.badge(t('u.up', { up: up, all: all }), up === all ? 'ok' : up === 0 ? 'danger' : 'warn', true),
                  x && up < all ? askOf(upAsk(x, up, cfg)) : null);
              } }
            ], ups, { empty: t('no.upstreams') }));
          }
          return h('div.stack', parts);
        },
        // Forward proxy: its routes. / 正向代理：其路由。
        'gw.forward': function (cfg, st, srcs) {
          var routes = withIndex((cfg.routes || []).filter(function (r) { return r.handler && r.handler.module === 'forward_proxy'; }));
          return routes.length ? routesTable(routes, srcs) : null;
        },
        // Layer 4: its services. / 四层代理：其服务。
        'gw.l4': function (cfg, st, srcs) {
          var svs = withIndex(cfg.services || []);
          if (!svs.length) return null;
          return UI.table([
            { label: t('name'), render: function (s) { return h('b', s.name || '#' + s._i); } },
            { label: t('listeners'), render: function (s) { return list(s.listeners); } },
            { label: t('upstream'), render: function (s) { return s.upstream ? h('code', s.upstream) : '—'; } },
            { label: t('server_names'), render: function (s) { return (s.server_names || []).length ? list(s.server_names) : '—'; } },
            { label: t('source'), render: function (s) { return UI.badge(srcs['/services/' + s._i] || '?'); } }
          ], svs, { empty: t('no.services') });
        },
        // TLS: the certificates served now, and the listeners' ACME names. / TLS：当前证书与监听的 ACME 名称。
        'gw.tls': function (cfg, st) {
          var certs = st.certificates || [], names = [];
          (cfg.listeners || []).forEach(function (l) {
            ((l && l.tls && l.tls.acme) || []).forEach(function (n) { if (names.indexOf(n) < 0) names.push(n); });
          });
          if (!certs.length && !names.length) return null;
          var parts = [];
          if (certs.length) parts.push(caption(t('b.certs')), FitConfig.certTable(UI, certs));
          if (names.length) parts.push(caption(t('b.acme')), UI.table([
            { label: t('b.name'), render: function (n) { return h('code.small', n); } }
          ], names.map(function (n) { return { name: n }; }), { empty: '—' }));
          return h('div.stack', parts);
        },
        // Cache: the zones in use and the routes that use them. / 缓存：使用中的缓存区与使用它的路由。
        'gw.cache': function (cfg) {
          var zones = {};
          (cfg.routes || []).forEach(function (r) {
            (r.middleware || []).forEach(function (mw) {
              if (!mw || mw.module !== 'cache') return;
              var z = (mw.params && mw.params.zone) || 'default';
              zones[z] = (zones[z] || 0) + 1;
            });
          });
          var names = Object.keys(zones);
          if (!names.length) return null;
          return UI.table([
            { label: t('b.zones'), render: function (n) { return h('b', n); } },
            { label: t('b.routes_n'), cls: 'num', render: function (n) { return zones[n]; } }
          ], names.map(function (n) { return { name: n, routes: zones[n] }; }), { empty: '—' });
        },
        // Streaming: its ingest ports, channels and push targets. / 流媒体：接入端口、频道与推流目标。
        'gw.streaming': function (cfg) {
          var s = cfg.streaming;
          if (!s) return null;
          var rows = [];
          [['rtmp', s.rtmp], ['rtsp', s.rtsp], ['srt', s.srt], ['webrtc', s.webrtc]].forEach(function (p) {
            if (p[1] && p[1].listen) rows.push({ kind: t('b.ingest'), name: p[0], detail: p[1].listen });
          });
          (s.channels || []).forEach(function (c) { rows.push({ kind: t('b.channel'), name: c && c.name, detail: (c && c.library) || '' }); });
          (s.push || []).forEach(function (p) { rows.push({ kind: t('b.push'), name: (p && p.stream) || '', detail: (p && p.url) || '' }); });
          return rows.length ? UI.table([
            { label: t('b.kind'), render: function (r) { return UI.badge(r.kind); } },
            { label: t('b.name'), render: function (r) { return r.name ? h('b', r.name) : '—'; } },
            { label: t('b.detail'), render: function (r) { return r.detail ? h('code.small', r.detail) : '—'; } }
          ], rows, { empty: '—' }) : null;
        },
        // Media auth: its policies. / 媒体认证：其策略。
        'gw.mediaauth': function (cfg) {
          var ps = cfg.media_auth || [];
          if (!ps.length) return null;
          return UI.table([
            { label: t('b.policy'), render: function (p) { return h('b', p.name); } },
            { label: t('b.tokens'), cls: 'num', render: function (p) { return (p.tokens || []).length; } },
            { label: t('b.users'), cls: 'num', render: function (p) { return (p.users || []).length; } },
            { label: t('b.public'), render: function (p) { return (p.public || []).length ? UI.badge(p.public.join(', ')) : '—'; } }
          ], ps, { empty: '—' });
        },
        // Media library: its libraries and roots. / 媒体库：其库与根目录。
        'gw.medialib': function (cfg) {
          var ls = cfg.media_library || [];
          if (!ls.length) return null;
          return UI.table([
            { label: t('b.library'), render: function (l) { return h('b', l.name); } },
            { label: t('b.roots'), render: function (l) { return (l.roots || []).map(function (r) { return [h('code.small', r), ' ']; }); } }
          ], ls, { empty: '—' });
        },
        // WebRTC: the roles running. / WebRTC：运行中的角色。
        'gw.webrtc': function (cfg) {
          var w = cfg.webrtc;
          if (!w) return null;
          var rows = [];
          if (w.turn) rows.push({ kind: t('b.turn'), detail: (w.turn.listen || '') });
          if (w.media) rows.push({ kind: t('b.media'), detail: (w.media.listen || '') });
          if (w.proxy) rows.push({ kind: t('b.webrtc_proxy'), detail: (w.proxy.listen || '') });
          return rows.length ? roleTable(rows) : null;
        },
        // The tunnel's pages: its roles. / 隧道页面：其角色。
        'gw.tunnel': function (cfg) {
          var app = cfg.tunnel;
          if (!app) return null;
          var rows = [];
          if (app.hub) rows.push(tunnelRow('hub', app.hub));
          if (app.node) rows.push(tunnelRow('node', app.node));
          if (app.proxy) rows.push(tunnelRow('proxy', app.proxy));
          return rows.length ? roleTable(rows) : null;
        },
        // The LLM's pages: its roles. / LLM 页面：其角色。
        'gw.llm': function (cfg) {
          var app = cfg.llm;
          if (!app) return null;
          var rows = [];
          if (app.hub) rows.push(llmRow('hub', app.hub));
          if (app.node) rows.push(llmRow('node', app.node));
          if (app.proxy) rows.push(llmRow('proxy', app.proxy));
          return rows.length ? roleTable(rows) : null;
        },
        // Each role's own page has its block. / 各角色自己的页面各有一块。
        'tunnel.hub': function (cfg) { return cfg.tunnel && cfg.tunnel.hub ? roleTable([tunnelRow('hub', cfg.tunnel.hub)]) : null; },
        'tunnel.node': function (cfg) { return cfg.tunnel && cfg.tunnel.node ? roleTable([tunnelRow('node', cfg.tunnel.node)]) : null; },
        'tunnel.proxy': function (cfg) { return cfg.tunnel && cfg.tunnel.proxy ? roleTable([tunnelRow('proxy', cfg.tunnel.proxy)]) : null; },
        'llm.hub': function (cfg) { return cfg.llm && cfg.llm.hub ? roleTable([llmRow('hub', cfg.llm.hub)]) : null; },
        'llm.node': function (cfg) { return cfg.llm && cfg.llm.node ? roleTable([llmRow('node', cfg.llm.node)]) : null; },
        'llm.proxy': function (cfg) { return cfg.llm && cfg.llm.proxy ? roleTable([llmRow('proxy', cfg.llm.proxy)]) : null; },
        // WebDAV: its shares, routes whose handler is webdav. / WebDAV：其共享，即处理器为 webdav 的路由。
        'gw.webdav': function (cfg, st, srcs) {
          var routes = withIndex((cfg.routes || []).filter(function (r) { return r.handler && r.handler.module === 'webdav'; }));
          if (!routes.length) return null;
          return UI.table([
            { label: t('b.share'), render: function (r) { return h('b', r.name || '#' + r._i); } },
            { label: t('b.root'), render: function (r) { return h('code.small', ((r.handler.params || {}).root) || '—'); } },
            { label: t('listeners'), render: function (r) { return list(r.listeners); } },
            { label: t('b.readonly'), render: function (r) { var p = r.handler.params || {}; return p.read_only ? UI.badge(t('b.readonly'), 'info') : '—'; } }
          ], routes, { empty: '—' });
        },
        // BitTorrent: the client, its published directories and the tracker. / BitTorrent：客户端、发布目录与 tracker。
        'bittorrent': function (cfg) {
          var bt = cfg.bittorrent;
          if (!bt) return null;
          var rows = [];
          if (bt.client) {
            rows.push({ kind: t('b.client'), name: bt.client.listen || '', detail: bt.client.data_dir || '' });
            (bt.client.publish || []).forEach(function (p) { rows.push({ kind: t('b.publish'), name: (p && p.name) || '', detail: (p && p.dir) || '' }); });
          }
          if (bt.tracker) rows.push({ kind: t('b.tracker'), name: bt.tracker.listen || '', detail: (bt.tracker.allow || []).length ? t('b.allow', { n: bt.tracker.allow.length }) : '' });
          return rows.length ? UI.table([
            { label: t('b.kind'), render: function (r) { return UI.badge(r.kind); } },
            { label: t('b.name'), render: function (r) { return r.name ? h('code.small', r.name) : '—'; } },
            { label: t('b.detail'), render: function (r) { return r.detail ? h('code.small', r.detail) : '—'; } }
          ], rows, { empty: '—' }) : null;
        },
        // Sync: its pipelines. / 数据同步：其管道。
        'sync': function (cfg) {
          var ps = (cfg.sync && cfg.sync.pipelines) || [];
          if (!ps.length) return null;
          return UI.table([
            { label: t('b.pipeline'), render: function (p) { return h('b', p.name); } },
            { label: t('b.src'), render: function (p) { return h('code.small', (p.source || {}).module || '?'); } },
            { label: t('b.sinks'), render: function (p) { return (p.sinks || []).map(function (s) { return [h('code.small', s.module || '?'), ' ']; }); } }
          ], ps, { empty: '—' });
        }
      };

      // roleTable is a block's roles: kind, name, listen and detail. / roleTable 为分块中的角色：类型、名称、监听与详情。
      function roleTable(rows) {
        return UI.table([
          { label: t('b.kind'), render: function (r) { return UI.badge(r.kind); } },
          { label: t('b.name'), render: function (r) { return r.name ? h('b', r.name) : '—'; } },
          { label: t('b.listen'), render: function (r) { return r.listen ? h('code.small', r.listen) : '—'; } },
          { label: t('b.detail'), render: function (r) { return r.detail ? h('span.small.muted', r.detail) : '—'; } }
        ], rows, { empty: '—' });
      }
      function tunnelRow(kind, r) {
        if (!r) return null;
        var detail = '';
        if (kind === 'hub') detail = (r.listeners || []).map(function (l) { return l.protocol + ' ' + l.address; }).join(', ');
        else if (kind === 'node') detail = t('b.services_n') + ': ' + (r.services || []).length + ' · ' + t('b.peers') + ': ' + (r.hubs || []).length;
        else detail = t('b.forwards') + ': ' + (r.forwards || []).length + ' · ' + t('b.peers') + ': ' + (r.hubs || []).length;
        return { kind: t('b.' + kind) || kind, name: r.name || '', listen: '', detail: detail };
      }
      function llmRow(kind, r) {
        if (!r) return null;
        var listen = r.listen && r.listen.address ? r.listen.address : '';
        var detail = t('b.peers') + ': ' + (r.peers || []).length;
        if (kind === 'node') detail += ' · ' + t('b.upstreams_n') + ': ' + (r.upstreams || []).length;
        if (kind === 'proxy' && r.api && r.api.address) detail += ' · API ' + r.api.address;
        return { kind: t('b.' + kind) || kind, name: r.name || '', listen: listen, detail: detail };
      }
      function page() {
        // A visit compares its own refreshes only. / 每次访问只比较本次访问中的刷新。
        prev = null;
        var el = sh.page('overview', t('mod.label'));
        var stamp = h('span.muted.small');
        var autoBox = h('input', { type: 'checkbox', checked: auto, onchange: function () { auto = autoBox.checked; } });
        UI.mount(sh.tools, stamp, h('label.check.small', autoBox, h('span', t('auto'))),
          UI.btn(t('refresh'), 'refresh', function () { load(); }, 'ghost sm'));
        var tiles = h('div.grid.grid--3'), spBox = h('div.ov-spikes.stack');
        var engBox = h('div'), hostBox = h('div'), asBox = h('div'), asErr = h('div');
        var srcBox = h('div'), shBox = h('div'), verBox = h('div'), featBox = h('div.stack'), cfgBox = h('div');
        // The configured things: every feature config's items in one table, each with its state and the page that edits
        // it, above the blocks that detail them. / 已配置的内容：各功能配置的条目汇成一张表，各含状态与编辑它的页面，
        // 位于详述它们的分块之上。
        var cfgCard = UI.card(t('fo.all'), cfgBox, null, true);
        var asCard = UI.card(t('sec.assistant'), h('div.stack', asBox, asErr), pageLink('#/ai/settings', 'settings', t('as.open')), true);
        UI.mount(el, spBox, tiles, cfgCard,
          UI.card(t('sec.listeners'), engBox, pageLink('#/gw.listeners/listeners', 'listen', t('edit')), true),
          UI.card(t('sec.hosts'), hostBox, pageLink('#/hosts/hosts', 'server', t('edit')), true),
          UI.card(t('sources'), srcBox, null, true),
          shBox,
          UI.card(t('versions'), verBox, pageLink('#/sys.versions/versions', 'history', t('all.versions')), true),
          featBox,
          asCard);

          // assistantBlock shows the assistant's state and the switch: on, its provider and model; off, what is missing, and the
          // way to the Settings page. It is hidden when this build has no assistant (GET /api/m/ai/settings answers 404).
          // assistantBlock 显示助手状态与开关：开启时给出提供方与模型，关闭时说明缺什么以及去设置页的入口；本构建没有助手
          // （GET /api/m/ai/settings 返回 404）时隐藏。
          function assistantBlock(v) {
            asCard.hidden = !v;
            if (!v) return;
            var S = (v && v.settings) || {}, provs = S.providers || [], model = null;
            if (S.default_model && S.default_model.model) model = { provider: S.default_model.provider, model: S.default_model.model };
            else if (provs[0] && (provs[0].models || [])[0]) model = { provider: provs[0].name, model: provs[0].models[0].name };
            function toggle(on, cb) {
              asErr.textContent = '';
              UI.other('ai').api('POST', '/api/state', { enabled: on, version: v.version }).then(function () {
                UI.toast(t(on ? 'as.onDone' : 'as.offDone'));
                load();
                if (window.WB && WB.refresh) WB.refresh();
              }, function (e) {
                cb.checked = !on;
                asErr.textContent = (e && e.message) || String(e);
              });
            }
            var cb = h('input', { type: 'checkbox', checked: !!v.enabled, disabled: !v.store, onchange: function () { toggle(cb.checked, cb); } });
            UI.mount(asBox, h('div.stack',
              h('div.row', h('label.check', cb, h('b', t('as.quick')), ' ', UI.badge(v.enabled ? t('as.on') : t('as.off'), v.enabled ? 'ok' : 'warn', true)),
                h('span.muted.small', v.source === 'store' ? t('as.store') : t('as.config')),
                model ? h('span.muted.small', t('as.providers', { n: provs.length }) + ' · ' + model.provider + ' / ' + model.model) : h('span.muted.small', t('as.providers', { n: provs.length }))),
              !v.store ? h('div.small.muted', t('as.noStore')) : null,
              !v.enabled && !model ? h('div.small.muted', t('as.noModel')) : null));
          }

        function load() {
          return Promise.all([UI.api('GET', '/api/status'), UI.api('GET', '/api/config/effective'), UI.api('GET', '/api/versions'),
            UI.other('ai').api('GET', '/api/settings').catch(function () { return null; })]).then(function (r) {
            if (!document.body.contains(el)) return;
            var st = r[0] || {}, eff = r[1] || {}, vs = r[2] || {};
            var cfg = eff.config || {}, srcs = sourcesByPath(eff);
            var ups = st.upstreams || [], certs = st.certificates || [];
            var up = 0, all = 0;
            ups.forEach(function (u) { all += (u.backends || []).length; up += (u.backends || []).filter(function (b) { return b.up; }).length; });
            var soon = certs.filter(function (c) { return Date.parse(c.not_after) - Date.now() < 14 * 86400e3; }).length;
            var rl = st.reloads || {}, cn = st.connections || {};
            spot(st, cfg);
            var ks = Object.keys(spikes).sort(function (a, b) { return spikes[b].at - spikes[a].at; });
            UI.mount(spBox, ks.map(function (k) {
              var x = spikes[k];
              return h('div.callout.callout--warn', h('span', UI.icon('activity'), ' ', x.text, ' ', h('span.muted.small', UI.ago(x.at / 1000))), askOf(x.ask));
            }));

            var versions = vs.versions || [], current = versions.filter(function (v) { return v.version === vs.current; })[0];
            UI.mount(tiles,
              UI.stat('layers', t('t.version'), current ? vlabel(current) : 'v' + (st.version == null ? '' : st.version), t('t.version.sub', { source: st.source, ago: UI.ago(sec(st.applied)) }), 'info'),
              UI.stat('refresh', t('t.reloads'), rl.succeeded, t('t.reloads.sub', { n: rl.failed || 0 }), rl.failed ? 'warn' : 'ok'),
              UI.stat('link', t('t.conns'), cn.open, t('t.conns.sub', { n: cn.refused || 0 })),
              UI.stat('route', t('t.routes'), (cfg.routes || []).length, t('t.routes.sub', { n: (cfg.services || []).length })),
              UI.stat('server', t('t.backends'), up + ' / ' + all, t('t.backends.sub', { n: ups.length }), up < all ? 'warn' : 'ok'),
              UI.stat('shield', t('t.certs'), certs.length, soon ? t('t.certs.soon', { n: soon }) : t('t.certs.ok'), soon ? 'warn' : 'ok'));

            if (window.FitFeatureOverview) UI.mount(cfgBox, FitFeatureOverview.table(UI, t, FitFeatureOverview.rows(cfg, t, st), { empty: t('fo.none') }));
            UI.mount(engBox, engineTable(cfg, st));
            UI.mount(hostBox, hostTable(cfg));
            assistantBlock(r[3]);

            var counts = {}, order = [];
            function bucket(n) { if (!counts[n]) { counts[n] = { listeners: 0, routes: 0, upstreams: 0, services: 0 }; order.push(n); } return counts[n]; }
            (eff.precedence || []).forEach(bucket);
            (eff.sources || []).forEach(function (s) {
              var parts = s.path.split('/'), c = bucket(s.source);
              if (parts.length === 3 && parts[1] in c) c[parts[1]]++;
            });
            UI.mount(srcBox, UI.table([
              { label: t('source'), render: function (n) { return UI.badge(n, 'primary'); } },
              { label: t('listeners'), cls: 'num', render: function (n) { return counts[n].listeners; } },
              { label: t('routes'), cls: 'num', render: function (n) { return counts[n].routes; } },
              { label: t('upstreams'), cls: 'num', render: function (n) { return counts[n].upstreams; } },
              { label: t('services'), cls: 'num', render: function (n) { return counts[n].services; } }
            ], order));

            var shadowed = eff.shadowed || [];
            UI.mount(shBox, shadowed.length ? UI.card(t('shadowed'), h('div', h('div.callout.callout--warn', { style: { margin: '12px 16px' } }, t('shadowed.note')), UI.table([
              { label: t('source'), render: function (s) { return UI.badge(s.source); } },
              { label: t('element'), render: function (s) { return h('code', s.from); } },
              { label: t('name'), render: function (s) { return s.name; } },
              { label: t('by'), render: function (s) { return s.by ? UI.badge(s.by) : '—'; } }
            ], shadowed)), null, true) : null);

            UI.mount(verBox, UI.table([
              { label: t('version'), render: function (v) { return h('span', h('b', vlabel(v)), v.version === vs.current ? [' ', UI.badge(t('running'), 'ok', true)] : null); } },
              { label: t('applied'), render: function (v) { var s = sec(v.applied); return h('span', UI.fmtTime(s), ' ', h('span.muted.small', UI.ago(s))); } },
              { label: t('source'), render: function (v) { return UI.badge(v.source); } }
            ], versions.slice(-5).reverse()));

            UI.mount(featBox, featureCards(cfg, st, srcs));

            stamp.textContent = t('updated', { time: new Date().toLocaleTimeString() });
          }).catch(UI.fail);
        }
        load();
        UI.every(5000, function () { if (auto) load(); });
      }
      return { routes: { 'overview': page } };
    }
  });
})();
