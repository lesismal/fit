// The listeners fit runs besides the engine's ports, shared by the Listeners page (gateway/engine.js) and the Overview's
// Listeners block (gateway/overview.js): the tunnel's hub, node and proxy, the LLM roles' mesh listeners, consoles and
// APIs, streaming's ingest ports, WebRTC's TURN, media and proxy ports, and BitTorrent's client and tracker. Each is the
// same row both pages list, so what the Listeners page shows is what the Overview shows.
//
// 引擎端口之外的监听，由监听页（gateway/engine.js）与概览的监听块（gateway/overview.js）共用：隧道 hub、node 与 proxy，
// LLM 各角色的 mesh、控制台与 API，流媒体的接入端口，WebRTC 的 TURN、媒体与代理端口，以及 BitTorrent 客户端与 tracker。
// 两个页面列出同样的行，使监听页显示的监听也出现在概览中。
(function () {
  'use strict';

  // The role labels are global, so both modules' t() resolve them: the engine's namespace has the same words, and the
  // Overview's has none of its own. / 角色标签放在全局，两个模块的 t() 都能解析：引擎的命名空间有同样的词，概览没有自己的。
  UI.addI18n({
    'en': {
      'e.role.tunnel': 'Tunnel', 'e.role.llm': 'LLM', 'e.role.streaming': 'Streaming', 'e.role.webrtc': 'WebRTC',
      'e.role.bt': 'BitTorrent', 'e.role.admin': 'Admin API', 'e.admin.listener': 'Listener', 'e.admin.tunnel': 'Tunnel'
    },
    'zh-CN': {
      'e.role.tunnel': '隧道', 'e.role.llm': 'LLM', 'e.role.streaming': '流媒体', 'e.role.webrtc': 'WebRTC',
      'e.role.bt': 'BitTorrent', 'e.role.admin': '管理 API', 'e.admin.listener': '监听', 'e.admin.tunnel': '隧道'
    }
  });

  // roles returns the listeners the roles in draft run, each {name, address, protocols, type, href}; t translates the
  // type. The engine's own ports are not here: each page adds those itself. / roles 返回 draft 中各角色运行的监听，
  // 每项为 {name, address, protocols, type, href}；t 翻译类型。引擎自己的端口不在此列，各页面自行添加。
  function roles(draft, t) {
    if (!draft) return [];
    t = t || function (k) { return k; };
    var out = [];
    // link is the page that edits a listener's part, with the part and the address in the hash's query so that the
    // menu marks this listener alone and the page shows its part alone. / link 为编辑某个监听所属部分的页面，
    // 部分与地址放在哈希的查询中，使菜单只标记这个监听、页面只显示它所属的部分。
    function link(page, part, address) {
      return page + '?part=' + encodeURIComponent(part) + '&addr=' + encodeURIComponent(address || '');
    }
    function add(type, name, address, protocols, href) {
      if (!address) return;
      out.push({ name: name, address: address, protocols: protocols || [], type: type, href: href });
    }
    function consoleOf(type, role, name, href) {
      if (role && role.console && role.console.address) {
        add(type, (name ? name + ' console' : 'console'), role.console.address, [role.console.cert_file ? 'https' : 'http'], href);
      }
    }
    var tun = draft.tunnel || {}, llm = draft.llm || {}, st = draft.streaming || {}, wr = draft.webrtc || {}, bt = draft.bittorrent || {};
    if (tun.hub) {
      var hn = tun.hub.name || 'hub';
      (tun.hub.listeners || []).forEach(function (l) {
        if (l && l.address) add(t('e.role.tunnel'), hn, l.address, [l.protocol || 'tcp'], link('#/gw.tunnel/tunnel', 'hub', l.address));
      });
      consoleOf(t('e.role.tunnel'), tun.hub, hn, link('#/gw.tunnel/tunnel', 'hub', tun.hub.console && tun.hub.console.address));
    }
    if (tun.node) consoleOf(t('e.role.tunnel'), tun.node, tun.node.name || 'node', link('#/gw.tunnel/tunnel', 'node', tun.node.console && tun.node.console.address));
    if (tun.proxy) {
      var pn = tun.proxy.name || 'proxy';
      (tun.proxy.forwards || []).forEach(function (f) {
        add(t('e.role.tunnel'), pn + ' → ' + (f.node || '') + '/' + (f.service || ''), f.listen, ['tcp'], link('#/gw.tunnel/tunnel', 'proxy', f.listen));
      });
      (tun.proxy.web_proxies || []).forEach(function (w) {
        add(t('e.role.tunnel'), pn + ' web ' + (w.name || ''), w.listen, ['tcp'], link('#/gw.tunnel/tunnel', 'proxy', w.listen));
      });
      consoleOf(t('e.role.tunnel'), tun.proxy, pn, link('#/gw.tunnel/tunnel', 'proxy', tun.proxy.console && tun.proxy.console.address));
    }
    function llmRole(role, kind) {
      if (!role) return;
      var n = role.name || kind;
      if (role.listen && role.listen.address) add(t('e.role.llm'), n + ' mesh', role.listen.address, ['wss'], link('#/gw.llm/llm', kind, role.listen.address));
      consoleOf(t('e.role.llm'), role, n, link('#/gw.llm/llm', kind, role.console && role.console.address));
      if (role.api && role.api.address) add(t('e.role.llm'), n + ' API', role.api.address, [role.api.cert_file ? 'https' : 'http'], link('#/gw.llm/llm', kind, role.api.address));
    }
    llmRole(llm.hub, 'hub');
    llmRole(llm.node, 'node');
    llmRole(llm.proxy, 'proxy');
    [['RTMP', 'rtmp', 'tcp'], ['RTSP', 'rtsp', 'tcp'], ['SRT', 'srt', 'udp'], ['WebRTC', 'webrtc', 'udp']].forEach(function (x) {
      var r = st[x[1]];
      if (r && r.listen) add(t('e.role.streaming'), x[0], r.listen, [x[2]], link('#/gw.streaming/streaming', x[1], r.listen));
    });
    if (wr.turn) {
      (wr.turn.listen || []).forEach(function (a) { add(t('e.role.webrtc'), 'TURN UDP', a, ['udp'], link('#/gw.webrtc/webrtc', 'turn', a)); });
      (wr.turn.listen_tcp || []).forEach(function (a) { add(t('e.role.webrtc'), 'TURN TCP', a, ['tcp'], link('#/gw.webrtc/webrtc', 'turn', a)); });
      (wr.turn.listen_tls || []).forEach(function (a) { add(t('e.role.webrtc'), 'TURN TLS', a, ['tls'], link('#/gw.webrtc/webrtc', 'turn', a)); });
    }
    if (wr.media && wr.media.listen) add(t('e.role.webrtc'), 'Media', wr.media.listen, ['udp'], link('#/gw.webrtc/webrtc', 'media', wr.media.listen));
    if (wr.proxy && wr.proxy.listen) add(t('e.role.webrtc'), 'Proxy', wr.proxy.listen, ['udp'], link('#/gw.webrtc/webrtc', 'proxy', wr.proxy.listen));
    if (bt.client && bt.client.listen) add(t('e.role.bt'), 'Client', bt.client.listen, ['tcp', 'udp'], link('#/bittorrent/config', 'client', bt.client.listen));
    if (bt.tracker && bt.tracker.listen) add(t('e.role.bt'), 'Tracker', bt.tracker.listen, ['udp'], link('#/bittorrent/config', 'tracker', bt.tracker.listen));
    return out;
  }

  // admin returns the Admin API's own listeners, as GET /status reports them: the listener the API serves and, when
  // it is on, the encrypted tunnel that forwards to it. They are not in the config draft, so they come from the
  // status, and both pages list them with the roles' listeners. / admin 返回 GET /status 报告的 Admin API 自己的监听：
  // API 所在的监听，以及启用时转发到它的加密隧道。它们不在配置草稿中，因此来自 status，两个页面与各角色的监听一起列出。
  function admin(status, t) {
    t = t || function (k) { return k; };
    var a = status && status.admin;
    if (!a) return [];
    var out = [], type = t('e.role.admin');
    if (a.api && a.api.address) {
      out.push({ name: t('e.admin.listener'), address: a.api.address, protocols: [a.api.tls ? 'https' : 'http'], type: type,
        href: '#/account/apitokens?listener=api', bound: a.api.bound });
    }
    if (a.tunnel && a.tunnel.enabled && a.tunnel.address) {
      out.push({ name: t('e.admin.tunnel'), address: a.tunnel.address, protocols: ['https'], type: type,
        href: '#/account/apitokens?listener=tunnel', bound: a.tunnel.bound });
    }
    return out;
  }

  window.FitListeners = window.FitListeners || {};
  window.FitListeners.roles = roles;
  window.FitListeners.admin = admin;
})();
