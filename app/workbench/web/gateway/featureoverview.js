// The configured things, as every feature config's Overview page and the Runtime Overview list them: one row for each
// listener, host, route, upstream, service, certificate, cache zone, streaming channel, media policy or library, WebRTC,
// tunnel or LLM role, WebDAV share, BitTorrent role and sync pipeline the config holds, with whether it is on, off or
// not configured, what it is, and the page that edits it. The same rows in both places, so that a feature's Overview
// shows exactly the feature's part of what the Runtime Overview shows. Needs ui.js, workbench.js and config.js.
//
// 已配置的内容，由每个“功能配置”的概览页与“运行时”的概览列出：配置中的每个监听、Host、路由、上游、服务、证书、缓存区、
// 流媒体频道、媒体策略或库、WebRTC、隧道与 LLM 角色、WebDAV 共享、BitTorrent 角色与同步管道各一行，含启用/未启用/未配置
// 状态、说明以及编辑它的页面。两处列出同样的行，使某个功能的概览正好是运行时概览中该功能的部分。
// 依赖 ui.js、workbench.js 与 config.js。
(function () {
  'use strict';

  UI.addI18n({
    'en': {
      'fo.overview': 'Overview', 'fo.title': '{feature} overview', 'fo.all': 'Configured',
      'fo.feature': 'Feature', 'fo.item': 'Item', 'fo.kind': 'Type', 'fo.state': 'State', 'fo.detail': 'Detail', 'fo.edit': 'Edit',
      'fo.on': 'On', 'fo.off': 'Off', 'fo.unset': 'Not configured', 'fo.none': 'Nothing is configured here yet.',
      'fo.note': 'What this feature has configured now, each with whether it is on and the page that edits it.'
    },
    'zh-CN': {
      'fo.overview': '概览', 'fo.title': '{feature} 概览', 'fo.all': '已配置',
      'fo.feature': '功能', 'fo.item': '条目', 'fo.kind': '类型', 'fo.state': '状态', 'fo.detail': '详情', 'fo.edit': '编辑',
      'fo.on': '已启用', 'fo.off': '未启用', 'fo.unset': '未配置', 'fo.none': '这里还没有配置任何内容。',
      'fo.note': '该功能当前已配置的内容，各含是否启用，以及编辑它的页面。'
    }
  });

  // ORDER is the feature config modules, in the menu's order. / ORDER 为功能配置的各模块，按菜单顺序。
  var ORDER = ['gw.listeners', 'hosts', 'gw.reverse', 'gw.forward', 'gw.l4', 'gw.tls', 'gw.cache', 'gw.streaming',
    'gw.mediaauth', 'gw.medialib', 'gw.webrtc', 'gw.tunnel', 'gw.llm', 'gw.webdav', 'bittorrent', 'sync'];

  function list(x) { return Array.isArray(x) ? x : []; }
  function enc(s) { return encodeURIComponent(String(s == null ? '' : s)); }
  function addr(a) { return a ? String(a) : ''; }
  function routesOf(cfg) { return list(cfg && cfg.routes); }
  function routesWith(cfg, modules) {
    return routesOf(cfg).filter(function (r) { return r && r.handler && modules.indexOf(r.handler.module) >= 0; });
  }
  function matchOf(r) {
    var m = (r && r.match) || {};
    return list(m.host).concat(list(m.path), list(m.method)).join(' ');
  }
  function routeName(r, i) { return (r && r.name) || matchOf(r) || '#' + (i + 1); }
  // disabled reports whether the config keeps a role and does not run it. / 配置是否保留了该角色但不运行它。
  function disabled(cfg) { return list(cfg && cfg.disabled); }
  function has(cfg, path) {
    var cur = cfg;
    var parts = String(path || '').split('.');
    for (var i = 0; i < parts.length; i++) {
      if (!cur || typeof cur !== 'object') return false;
      cur = cur[parts[i]];
    }
    return cur != null;
  }
  function roleState(cfg, id) { return has(cfg, id) ? (disabled(cfg).indexOf(id) >= 0 ? 'off' : 'on') : 'unset'; }

  // role is a row of a role the config sets, or none when it does not set it. / role 为配置设置的角色的一行，未设置时没有。
  function role(cfg, id, kind, detail, href) {
    var st = roleState(cfg, id);
    if (st === 'unset') return null;
    return { name: id, kind: kind, state: st, detail: detail || '', href: href };
  }
  function row(name, kind, detail, href, state) {
    return { name: name || '', kind: kind || '', state: state || 'on', detail: detail || '', href: href || '' };
  }
  function onBadge(t, state) { return state === 'on' ? t('fo.on') : state === 'off' ? t('fo.off') : t('fo.unset'); }

  // ROWS builds a feature's rows from a config, effective or draft. t words the few labels; st is the Admin API's
  // /status answer, for the certificates served, and may be null. / ROWS 由配置（生效的或草稿）构造某功能的行；st 为
  // /status 的应答（所服务的证书），可为 null。
  var ROWS = {
    // The listeners: the configured ones, or the two automatic HTTPS makes when none is written. / 监听：已配置的，或未写
    // 监听时自动 HTTPS 生成的两个。
    'gw.listeners': function (cfg, st, t) {
      var out = list(cfg.listeners).map(function (l) {
        return row(l.name, list(l.protocols).join(' ') || (l.tls ? 'http/1.1 h2' : 'http/1.1'), addr(l.address),
          '#/gw.listeners/listeners?port=' + enc(l.name), l.disabled ? 'off' : 'on');
      });
      if (out.length) return out;
      var a = cfg.auto_https || {};
      if (a.disable) return out;
      if (!a.disable_redirects) out.push(row('http', 'http/1.1', ':' + (a.http_port || 80), '#/gw.tls/auto_https?port=http'));
      out.push(row('https', 'http/1.1 h2', ':' + (a.https_port || 443), '#/gw.tls/auto_https?port=https'));
      return out;
    },
    // The hosts the config writes; the engine's own names are on the Host page and the Runtime Overview. / 配置写入的
    // Host；引擎自己的名称在 Host 页与运行时概览中。
    'hosts': function (cfg) {
      return list(cfg.hosts).map(function (x) {
        return row(x.name, 'host', list(x.listeners).join(', ') || '', '#/hosts/hosts');
      });
    },
    'gw.reverse': function (cfg) {
      var out = list(cfg.upstreams).map(function (u) {
        return row(u.name, 'upstream', list(u.addresses).join(', '), '#/gw.reverse/upstreams');
      });
      out = out.concat(routesWith(cfg, ['proxy']).map(function (r, i) {
        var p = (r.handler && r.handler.params) || {};
        return row(routeName(r, i), 'route', (p.upstream ? '→ ' + p.upstream : '') + (list(r.listeners).length ? ' @' + r.listeners.join(',') : ''),
          '#/gw.reverse/routes?handler=proxy');
      }));
      return out;
    },
    'gw.forward': function (cfg) {
      return routesWith(cfg, ['forward_proxy']).map(function (r, i) {
        return row(routeName(r, i), 'route', list(r.listeners).join(', ') || '', '#/gw.forward/routes');
      });
    },
    'gw.l4': function (cfg) {
      return list(cfg.services).map(function (s) {
        return row(s.name, 'service', (s.upstream ? '→ ' + s.upstream : '') + (list(s.listeners).length ? ' @' + s.listeners.join(',') : ''),
          '#/gw.l4/services');
      });
    },
    'gw.tls': function (cfg, st) {
      var out = [];
      list(cfg.listeners).forEach(function (l) {
        var tls = l && l.tls;
        if (!tls) return;
        var certs = list(tls.certificates).length, names = list(tls.acme).length;
        if (!certs && !names && !tls.on_demand && !(tls.client_auth && list(tls.client_auth.ca_files).length)) return;
        out.push(row(l.name, 'tls', (certs ? certs + ' certificates' : '') + (names ? (certs ? ' · ' : '') + names + ' ACME names' : '') +
          (tls.on_demand ? (certs || names ? ' · ' : '') + 'on demand' : ''), '#/gw.tls/certs?port=' + enc(l.name)));
      });
      if (!(cfg.auto_https && cfg.auto_https.disable)) {
        out.push(row('auto_https', 'automatic HTTPS', ':' + ((cfg.auto_https && cfg.auto_https.https_port) || 443), '#/gw.tls/auto_https'));
      }
      return out;
    },
    'gw.cache': function (cfg) {
      var zones = {}, order = [];
      routesOf(cfg).forEach(function (r) {
        list(r.middleware).forEach(function (mw) {
          if (!mw || mw.module !== 'cache') return;
          var z = (mw.params && mw.params.zone) || 'default';
          if (!(z in zones)) { zones[z] = 0; order.push(z); }
          zones[z]++;
        });
      });
      return order.map(function (z) { return row(z, 'zone', zones[z] + ' routes', '#/gw.cache/zones'); });
    },
    'gw.streaming': function (cfg) {
      var s = cfg.streaming, out = [];
      if (!s) return out;
      [['rtmp', 'rtmp'], ['rtsp', 'rtsp'], ['srt', 'srt'], ['webrtc', 'webrtc']].forEach(function (x) {
        if (s[x[0]] && s[x[0]].listen) out.push(row(x[0], 'ingest', s[x[0]].listen, '#/gw.streaming/streaming?part=' + x[0]));
      });
      list(s.channels).forEach(function (c) { out.push(row(c && c.name, 'channel', (c && c.library) || '', '#/gw.medialib/channels')); });
      list(s.push).forEach(function (p) { out.push(row((p && p.stream) || '', 'push', (p && p.url) || '', '#/gw.streaming/streaming')); });
      return out;
    },
    'gw.mediaauth': function (cfg) {
      return list(cfg.media_auth).map(function (p) {
        return row(p.name, 'policy', list(p.tokens).length + ' tokens · ' + list(p.users).length + ' users', '#/gw.mediaauth/media_auth');
      });
    },
    'gw.medialib': function (cfg) {
      return list(cfg.media_library).map(function (l) {
        return row(l.name, 'library', list(l.roots).join(', '), '#/gw.medialib/config');
      });
    },
    'gw.webrtc': function (cfg) {
      var w = cfg.webrtc || {};
      return [
        role(cfg, 'webrtc.turn', 'turn', list(w.turn && w.turn.listen).join(', '), '#/gw.webrtc/webrtc?part=turn'),
        role(cfg, 'webrtc.media', 'media', (w.media && w.media.listen) || '', '#/gw.webrtc/webrtc?part=media'),
        role(cfg, 'webrtc.proxy', 'proxy', (w.proxy && w.proxy.listen) || '', '#/gw.webrtc/webrtc?part=proxy')
      ].filter(Boolean);
    },
    'gw.tunnel': function (cfg) {
      var tn = cfg.tunnel || {};
      return [
        role(cfg, 'tunnel.hub', 'hub', list(tn.hub && tn.hub.listeners).map(function (l) { return l.protocol + ' ' + l.address; }).join(', '), '#/gw.tunnel/tunnel?part=hub'),
        role(cfg, 'tunnel.node', 'node', (tn.node && tn.node.name) || '', '#/gw.tunnel/tunnel?part=node'),
        role(cfg, 'tunnel.proxy', 'proxy', (tn.proxy && tn.proxy.name) || '', '#/gw.tunnel/tunnel?part=proxy')
      ].filter(Boolean);
    },
    'gw.llm': function (cfg) {
      var lm = cfg.llm || {};
      function mesh(r) { return (r && r.listen && r.listen.address) || ''; }
      return [
        role(cfg, 'llm.hub', 'hub', mesh(lm.hub), '#/gw.llm/llm?part=hub'),
        role(cfg, 'llm.node', 'node', mesh(lm.node), '#/gw.llm/llm?part=node'),
        role(cfg, 'llm.proxy', 'proxy', mesh(lm.proxy), '#/gw.llm/llm?part=proxy')
      ].filter(Boolean);
    },
    'gw.webdav': function (cfg) {
      return routesWith(cfg, ['webdav']).map(function (r, i) {
        return row(routeName(r, i), 'share', ((r.handler.params || {}).root) || '', '#/gw.webdav/webdav');
      });
    },
    'bittorrent': function (cfg) {
      var bt = cfg.bittorrent || {};
      // The BitTorrent pages are served while the client or the tracker runs; with both off, the role's config is edited
      // on the JSON page, which is all a stopped module leaves. / BitTorrent 页面在客户端或 tracker 运行时提供；两者都
      // 关闭时，角色的配置在 JSON 页编辑，这是已停止模块留下的全部。
      var on = roleState(cfg, 'bittorrent.client') === 'on' || roleState(cfg, 'bittorrent.tracker') === 'on';
      var href = on ? '#/bittorrent/config' : '#/sys.json/json';
      return [
        role(cfg, 'bittorrent.client', 'client', (bt.client && bt.client.listen) || '', on ? href + '?part=client' : href),
        role(cfg, 'bittorrent.tracker', 'tracker', (bt.tracker && bt.tracker.listen) || '', on ? href + '?part=tracker' : href)
      ].filter(Boolean);
    },
    'sync': function (cfg) {
      // A stopped sync role's pages are not served; its pipelines are edited on the JSON page then. / 已停止的 sync 角色
      // 不提供页面，此时其管道在 JSON 页编辑。
      var href = roleState(cfg, 'sync') === 'on' ? '#/sync/pipelines' : '#/sys.json/json';
      return list(cfg.sync && cfg.sync.pipelines).map(function (p) {
        return row(p.name, 'pipeline', ((p.source || {}).module || '') || '', href);
      });
    }
  };

  // rows returns the rows of the features named by ids (all of them when ids is left out), with each row's feature and
  // its menu label: [{feature, label, name, kind, state, detail, href}]. / rows 返回 ids 所指功能的各行（未给出时为全部），
  // 每行带所属功能及其菜单名称。
  function rows(cfg, t, st, ids) {
    var order = ids && ids.length ? ids : ORDER;
    var labels = {};
    if (window.WB && WB.menu) WB.menu().forEach(function (m) { labels[m.id] = m.label; });
    var out = [];
    order.forEach(function (id) {
      var fn = ROWS[id];
      if (!fn) return;
      var body = [];
      try { body = fn(cfg || {}, st, t) || []; } catch (e) { body = []; }
      body.forEach(function (r) {
        r.feature = id;
        r.label = labels[id] || id;
        out.push(r);
      });
    });
    return out;
  }

  // table is the rows as a table; opts.noFeature leaves out the feature column, for one feature's page.
  // table 把行绘制成表格；opts.noFeature 不画功能列，供单个功能的页面使用。
  function table(UI, t, list, opts) {
    opts = opts || {};
    var cols = [];
    if (!opts.noFeature) cols.push({ label: t('fo.feature'), render: function (r) { return UI.badge(r.label); } });
    cols.push(
      { label: t('fo.item'), render: function (r) { return r.name ? UI.h('b', r.name) : '—'; } },
      { label: t('fo.kind'), render: function (r) { return r.kind ? UI.h('code.small', r.kind) : '—'; } },
      { label: t('fo.state'), render: function (r) { return UI.badge(onBadge(t, r.state), r.state === 'on' ? 'ok' : r.state === 'off' ? 'warn' : '', true); } },
      { label: t('fo.detail'), render: function (r) { return r.detail ? UI.h('span.small.muted', r.detail) : '—'; } },
      { label: '', cls: 'actions', render: function (r) {
        return r.href ? UI.h('a.btn.btn--ghost.btn--sm', { href: r.href }, t('fo.edit')) : '—';
      } }
    );
    return UI.table(cols, list, { empty: opts.empty || t('fo.none') });
  }

  // shown are the Overview boxes drawn, so that a config applied anywhere redraws them: the pages stay open across a
  // save, as the menu does. / shown 为已绘制的概览框，任何地方应用的配置都重绘它们：保存后页面保持打开，与菜单一致。
  var shown = [];
  window.addEventListener('fit:config', function () {
    shown = shown.filter(function (x) { return document.body.contains(x.el); });
    shown.forEach(draw);
  });
  function draw(x) {
    UI.mount(x.box, table(x.ui, x.t, rows(FitConfig.with(x.ui).draft || {}, x.t, null, [x.id]), { noFeature: true }));
  }
  // render draws one feature's Overview page: the note, then the rows. / render 绘制一个功能的概览页：说明与各行。
  function render(UI, sh, id) {
    var t = UI.t, C = FitConfig.with(UI), h = UI.h;
    var label = id;
    if (window.WB && WB.menu) WB.menu().forEach(function (m) { if (m.id === id) label = m.label; });
    var el = sh.page('overview', t('fo.title', { feature: label }));
    return C.ensure().then(function () {
      var box = h('div'), x = { ui: UI, t: t, id: id, el: el, box: box };
      UI.mount(el, h('div.stack', h('div.callout', UI.icon('info'), ' ', t('fo.note')), box));
      shown.push(x);
      draw(x);
    });
  }

  window.FitFeatureOverview = {
    order: ORDER,
    rows: rows,
    table: table,
    render: render,
    nav: function () { return { id: 'overview', icon: 'dashboard', label: 'fo.overview' }; },
    // card is the Runtime Overview's block of the configured things: the rows of every feature in the menu's order.
    // card 为运行时概览的“已配置”分块：按菜单顺序列出每个功能的各行。
    card: function (UI, t, cfg, st) {
      return UI.card(t('fo.all'), table(UI, t, rows(cfg, t, st)), null, true);
    }
  };
})();
