// The Host page: every host name the engine serves, read from the config's shared draft — the routes' match.host
// values on the listeners each route serves, the listeners' explicit tls.acme names, the names HTTPS by default
// certifies when no listener is written, and the services' server_names of layer 4 — grouped by name and sorted,
// read-only, each with a link to the page that owns the source; then the config's hosts member, edited through
// config.js's draft and saved by the standard Save and apply bar. Needs ui.js, workbench.js and config.js.
//
// Host 页面：引擎提供的全部主机名，读自配置的共享草稿——各路由在其所服务监听上的 match.host、监听显式 tls.acme
// 的名称、未写监听时自动 HTTPS 签发证书的名称，以及四层服务的 server_names——按名称分组排序，只读，每项带指向其来源
// 所属页面的链接；然后是配置的 hosts 成员，经 config.js 的草稿编辑，由标准的“保存并应用”栏保存。
// 依赖 ui.js、workbench.js 与 config.js。
(function () {
  'use strict';

  // [key, en, zh] / [键, 英文, 中文]
  var WORDS = [
    ['m.hosts', 'Host', 'Host'],
    ['h.engine', 'From the engine', '引擎'], ['h.configured', 'Configured', '配置'],
    ['h.engine.note', 'The host names the engine serves, from every source: the routes\' match.host values on the listeners each route serves, the listeners\' explicit tls.acme names, the names HTTPS by default certifies when no listener is written, and the services\' server_names of layer 4. Edit them on the pages each row links to.',
      '引擎提供的全部主机名及其来源：各路由在其所服务监听上的 match.host、监听显式 tls.acme 的名称、未写监听时自动 HTTPS 签发证书的名称，以及四层服务的 server_names。请在每行链接到的页面中编辑。'],
    ['h.host', 'Host', '主机名'], ['h.type', 'Type', '类型'], ['h.listeners', 'Listeners', '监听'], ['h.from', 'From', '来源'],
    ['h.type.engine', 'Engine', '引擎'],
    ['h.src.route', 'Route', '路由'], ['h.src.acme', 'ACME', 'ACME'], ['h.src.auto', 'Automatic HTTPS', '默认 HTTPS'],
    ['h.src.l4', 'L4', '四层'],
    ['h.none.engine', 'No host name is served yet: add a route with a match.host, a listener tls.acme name, or a service with server_names.',
      '还没有提供任何主机名：请添加带 match.host 的路由、监听的 tls.acme 名称，或带 server_names 的四层服务。'],
    ['h.every', 'every listener', '所有监听'],
    ['h.note.hosts', 'The hosts member names host names fit serves beyond those its routes match: HTTPS by default obtains certificates for them, and each names the listeners it belongs to with a note. The list above is read-only; these are saved with the config by the Save and apply bar.',
      'hosts 成员列出 fit 提供、超出其路由所匹配的主机名：自动 HTTPS 为它们获取证书，每项可注明所属监听器与备注。上方列表只读；这里的修改由“保存并应用”栏随配置一起保存。'],
    ['h.add', 'Add host', '添加主机'], ['h.none', 'No host is configured.', '还没有配置主机。'],
    ['h.raw.note', 'This is the hosts member of the config: every host, whole.', '这是配置的 hosts 成员：全部主机的完整内容。']
  ];

  // OWNER is the page that edits each source, for a row's link. / OWNER 为各来源的编辑页面，供行内链接使用。
  var OWNER = { route: '#/gw.reverse/routes', acme: '#/gw.tls/acme', auto: '#/gw.tls/auto_https', l4: '#/gw.l4/services' };
  // ORDER is the sources' order within one name. / ORDER 为一个名称内各来源的排列顺序。
  var ORDER = { route: 0, acme: 1, auto: 2, l4: 3 };
  var KIND = { route: 'primary', acme: 'ok', auto: 'info', l4: 'warn' };

  // autoHTTPSOn is HTTPS by default as config/autohttps.go and engine.js have it: on unless the config turns it off.
  // autoHTTPSOn 与 config/autohttps.go 及 engine.js 相同：除非配置关闭，自动 HTTPS 即开启。
  function autoHTTPSOn(draft) { return !(draft && draft.auto_https && draft.auto_https.disable); }
  // autoHTTPSName mirrors config/autohttps.go's AutoHTTPSName: a name of two labels or more, not a wildcard, an IP
  // address or a name only a private network resolves. It says which names HTTPS by default obtains certificates for.
  // autoHTTPSName 与 config/autohttps.go 的 AutoHTTPSName 相同：两个标签以上的名称，且不是通配符、IP 地址或只有私有网络
  // 能解析的名称。它决定自动 HTTPS 为哪些名称获取证书。
  function autoHTTPSName(host) {
    var name = String(host || '').trim().toLowerCase().replace(/\.$/, '');
    if (!name || name.charAt(0) === '*' || name.indexOf('.') < 0 || name.indexOf(':') >= 0) return false;
    if (/^\d{1,3}(\.\d{1,3}){3}$/.test(name)) return false;
    var priv = ['localhost', 'local', 'internal', 'home.arpa', 'invalid'];
    for (var i = 0; i < priv.length; i++) {
      if (name === priv[i] || name.slice(-(priv[i].length + 1)) === '.' + priv[i]) return false;
    }
    return true;
  }

  // engineListeners is what the engine serves as listeners: those the config writes, or, when it writes none and
  // HTTPS by default is on, the https and http ones it makes. / 引擎提供的监听：配置写入的，或未写且自动 HTTPS 开启时它
  // 生成的 https 与 http。
  function engineListeners(draft) {
    var ls = (draft && draft.listeners) || [], a = (draft && draft.auto_https) || {};
    if (ls.length) {
      return ls.map(function (l) { return { name: (l && l.name) || '?', address: (l && l.address) || '' }; });
    }
    if (!autoHTTPSOn(draft)) return [];
    var out = [{ name: 'https', address: ':' + (a.https_port || 443) }];
    if (!a.disable_redirects) out.push({ name: 'http', address: ':' + (a.http_port || 80) });
    return out;
  }

  // engineHosts groups the host names the engine serves by name, each once, with every source that names it. Rows are
  // {name, sources: [{source, listeners, detail}]}, sorted by name and by source; the listeners are names with their
  // addresses. / engineHosts 按名称分组引擎所提供的主机名，每个一次，含每个提到它的来源。行对象为
  // {name, sources: [{source, listeners, detail}]}，按名称和来源排序；listeners 为名称及其地址。
  function engineHosts(draft) {
    var ls = engineListeners(draft), address = {}, all = [], rows = [], by = {};
    ls.forEach(function (l) { address[l.name] = l.address; all.push(l.name); });
    function add(name, source, listeners, detail) {
      name = String(name || '').trim();
      if (!name) return;
      var key = name.toLowerCase().replace(/\.$/, '');
      if (!by[key]) {
        by[key] = { name: name, sources: [], seen: {} };
        rows.push(by[key]);
      }
      var row = by[key], k = source + '|' + listeners.join(',') + '|' + (detail || '');
      if (row.seen[k]) return;
      row.seen[k] = 1;
      row.sources.push({ source: source, listeners: listeners, detail: detail || '' });
    }
    // The routes' match.host values, on the listeners each route serves. / 路由的 match.host，及其所服务的监听。
    (draft.routes || []).forEach(function (r) {
      var names = (r && r.match && r.match.host) || [];
      var serve = r && r.listeners && r.listeners.length ? r.listeners.slice() : all.slice();
      names.forEach(function (n) { add(n, 'route', serve, (r && r.name) || names.join(', ')); });
    });
    // The listeners' explicit tls.acme names. / 监听显式 tls.acme 中的名称。
    (draft.listeners || []).forEach(function (l) {
      var acme = (l && l.tls && l.tls.acme) || [];
      acme.forEach(function (n) { add(n, 'acme', [(l && l.name) || '?'], ''); });
    });
    // HTTPS by default: with no listener written, the names it certifies, from the routes and from the hosts member.
    // 自动 HTTPS：未写监听时它签发证书的名称，来自路由与 hosts 成员。
    if (!(draft.listeners || []).length && autoHTTPSOn(draft)) {
      var auto = all.indexOf('https') >= 0 ? ['https'] : [];
      (draft.routes || []).forEach(function (r) {
        ((r && r.match && r.match.host) || []).forEach(function (n) { if (autoHTTPSName(n)) add(n, 'auto', auto); });
      });
      (draft.hosts || []).forEach(function (x) { if (x && autoHTTPSName(x.name)) add(x.name, 'auto', auto); });
    }
    // The services' server_names, which pick a service by the TLS ClientHello of a tcp connection (L4 SNI).
    // 四层服务的 server_names：按 tcp 连接的 TLS ClientHello（SNI）选择服务。
    (draft.services || []).forEach(function (sv) {
      (sv && sv.server_names || []).forEach(function (n) { add(n, 'l4', (sv.listeners || []).slice(), (sv && sv.name) || ''); });
    });
    rows.sort(function (a, b) { return a.name.toLowerCase() < b.name.toLowerCase() ? -1 : a.name.toLowerCase() > b.name.toLowerCase() ? 1 : 0; });
    rows.forEach(function (row) { row.sources.sort(function (a, b) { return ORDER[a.source] - ORDER[b.source]; }); });
    return { rows: rows, address: address };
  }

  function chips(UI, list) { return list.filter(Boolean).map(function (x) { return typeof x === 'string' ? UI.h('span.muted.small', x) : x; }); }
  // listenerText is a row's listeners, each as "name address". / listenerText 为行内监听，每个写成“名称 地址”。
  function listenerText(listeners, address) {
    var seen = {};
    return (listeners || []).filter(function (n) {
      if (seen[n]) return false;
      seen[n] = 1;
      return true;
    }).map(function (n) { return n + (address[n] ? ' ' + address[n] : ''); });
  }

  WB.module({
    id: 'hosts', server: 'admin', group: 'gateway', order: 2.5, icon: 'server', label: 'm.hosts', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'hosts', icon: 'server', label: 'm.hosts' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      return {
        routes: {
          'overview': function () { FitFeatureOverview.render(UI, sh, 'hosts'); },
          'hosts': function () {
            var C = FitConfig.with(UI);
            var el = sh.page('hosts', t('m.hosts'));
            return C.page(el, sh, function (body) {
              var engine = engineHosts(C.draft);
              body.appendChild(h('div.callout', UI.icon('info'), ' ', t('h.engine.note')));
              body.appendChild(UI.card(t('h.engine'), UI.table([
                { label: t('h.host'), render: function (x) {
                  if (!x.first) return h('span.muted.small', '↳');
                  return h('b', x.name);
                } },
                { label: t('h.type'), render: function () { return UI.badge(t('h.type.engine'), 'info'); } },
                { label: t('h.from'), render: function (x) {
                  return h('a', { href: OWNER[x.source] }, UI.badge(t('h.src.' + x.source), KIND[x.source], true),
                    x.detail ? h('span.muted.small', ' ' + x.detail) : null);
                } },
                { label: t('h.listeners'), render: function (x) {
                  var names = listenerText(x.listeners, engine.address);
                  return names.length ? names.map(function (n) { return h('code.small', n); }) : h('span.muted', '—');
                } }
              ], flatten(engine.rows), { empty: t('h.none.engine') }), null, true));
              body.appendChild(h('h3.lg-sec', t('h.configured')));
              body.appendChild(h('div.callout', UI.icon('info'), ' ', t('h.note.hosts')));
              body.appendChild(C.section('hosts', {
                addLabel: t('h.add'), empty: t('h.none'),
                make: function (arr) { return { name: C.uniqueName(arr, 'example.com'), listeners: [], note: '' }; },
                chips: function (x) {
                  return chips(UI, [
                    x && x.listeners && x.listeners.length ? h('span.muted.small', '@' + x.listeners.join(',')) : h('span.muted.small', t('h.every')),
                    x && x.note ? h('span.muted.small', x.note) : null
                  ]);
                }
              }));
            }, { members: ['hosts'], rawNote: t('h.raw.note') });
          }
        }
      };
    }
  });

  // flatten turns the grouped rows into the table's, one per source, the name written once per group and marked so
  // that the rows after it show a continuation mark. / flatten 把分组后的行展开为表格行，每个来源一行，名称每组只写一次，
  // 其后的行显示续行标记。
  function flatten(rows) {
    var out = [];
    rows.forEach(function (row) {
      row.sources.forEach(function (s, i) {
        out.push({ name: row.name, first: i === 0, source: s.source, listeners: s.listeners, detail: s.detail });
      });
    });
    return out;
  }

  // A problem on the hosts member links to this page, from any page's save. / 该成员的问题从任何页面的保存链接到本页。
  FitConfig.with(UI.scope('admin', 'hosts')).place(function (path) { return /^hosts\b/.test(path || '') ? '#/hosts/hosts' : null; });
})();
