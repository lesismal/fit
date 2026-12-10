// The gateway's feature pages: the config's streaming, media-auth, WebRTC, tunnel-role and LLM-role members, each on a
// page of its own in the menu instead of under Global. Each page edits one top-level member through config.js's shared
// draft, and so has the UI/.conf/.yaml/.json tabs; a problem of a save links to the page where that member is edited,
// whichever page is being saved. The tunnel and LLM pages say that their roles start when the config is applied, and
// the streaming and WebRTC modules have a routes page of their own, where the routes of their handlers are edited
// (I245). Needs ui.js, workbench.js and config.js.
//
// 网关的功能页面：配置的流媒体、媒体认证、WebRTC、隧道角色与 LLM 角色成员，各自在菜单中独立成页，而不再收在“通用”
// 之下。每页经 config.js 的共享草稿编辑一个顶层成员，因而有 UI/.conf/.yaml/.json 标签页；保存的问题会链接到编辑该成员的
// 页面，无论保存的是哪个页面。隧道与 LLM 页面说明其角色在配置应用后启动；流媒体与 WebRTC 模块各有自己的路由页面，
// 在其中编辑其处理器的路由（I245）。
// 依赖 ui.js、workbench.js 与 config.js。
(function () {
  'use strict';

  // [key, en, zh] / [键, 英文, 中文]
  var WORDS = [
    ['s.streaming', 'Streaming', '流媒体'], ['s.mediaauth', 'Media auth', '媒体认证'], ['s.webrtc', 'WebRTC', 'WebRTC'],
    ['s.tunnel', 'Tunnel roles', '隧道角色'], ['s.llm', 'LLM roles', 'LLM 角色'],
    ['note.streaming', 'The streaming handlers themselves — HLS, HTTP-FLV and WHIP/WHEP pushing — are set on routes:',
      '流媒体处理器本身（HLS、HTTP-FLV 与 WHIP/WHEP 推流）在路由中设置：'],
    ['note.routes', 'the streaming routes', '流媒体路由'],
    ['r.streaming', 'Streaming routes', '流媒体路由'], ['r.mediaauth', 'Token routes', '令牌路由'],
    ['r.mediaauth.note', 'Routes whose handler is media_tokens: a business backend asks them for the time-limited tokens of a media_auth policy, and revokes them. Each needs a middleware that authenticates the caller.',
      '处理器为 media_tokens 的路由：业务后端向其申请某个 media_auth 策略的限时令牌，并吊销它们。每条路由都需要认证调用者的中间件。'], ['r.webrtc', 'WebRTC routes', 'WebRTC 路由'],
    ['r.streaming.note', 'Routes whose handler is hls, httpflv, stream_whip or stream_whep: HLS and HTTP-FLV playback, WHIP publishing and WHEP playing of the streams.',
      '处理器为 hls、httpflv、stream_whip 或 stream_whep 的路由：HLS 与 HTTP-FLV 播放、WHIP 推流与 WHEP 播放。'],
    ['r.webrtc.note', 'Routes whose handler is whip, whep or webrtc_proxy: the WebRTC media server\'s publish and play endpoints, and the WebRTC proxy.',
      '处理器为 whip、whep 或 webrtc_proxy 的路由：WebRTC 媒体服务器的推流与播放端点，以及 WebRTC 代理。'],
    ['role.note', 'A role set here starts when the config is applied, and stops when it is left out. Its own pages show under this module in the menu once it runs.',
      '在这里设置的角色在配置应用后启动，移除后停止。角色运行后，其页面会出现在菜单中本模块的条目下。'],
    ['part.addr', 'Listener {addr}', '监听 {addr}'], ['part.all', 'All', '全部']
  ];

  // PAGES maps the config member each page edits to the page's route: a save's problems link there, wherever they are
  // found. Registered before any page draws, so that it holds for a save from any page.
  // PAGES 为各页编辑的配置成员与其页面路由：保存的问题从任意页面链接到这里。在绘制任何页面之前注册，故对任何页面的保存都有效。
  var PAGES = {
    streaming: '#/gw.streaming/streaming', media_auth: '#/gw.mediaauth/media_auth', webrtc: '#/gw.webrtc/webrtc',
    tunnel: '#/gw.tunnel/tunnel', llm: '#/gw.llm/llm'
  };
  FitConfig.with(UI.scope('admin', 'gw.features')).place(function (path) {
    var m = /^([A-Za-z_]+)/.exec(path || '');
    return m && PAGES[m[1]] ? PAGES[m[1]] : null;
  });

  // ROUTES are the modules with routes of their own: the handlers, a new route's path for each, and the page's words.
  // ROUTES 为有自己路由的模块：处理器、各处理器新路由的路径，以及页面的文字。
  var ROUTES = {
    'gw.streaming': { modules: ['hls', 'httpflv', 'stream_whip', 'stream_whep'], label: 'r.streaming', note: 'r.streaming.note',
      paths: { hls: '/hls/*', httpflv: '/live/*', stream_whip: '/whip/*', stream_whep: '/whep/*' } },
    'gw.mediaauth': { modules: ['media_tokens'], label: 'r.mediaauth', note: 'r.mediaauth.note', paths: { media_tokens: '/media-tokens/*' } },
    'gw.webrtc': { modules: ['whip', 'whep', 'webrtc_proxy'], label: 'r.webrtc', note: 'r.webrtc.note',
      paths: { whip: '/whip/*', whep: '/whep/*', webrtc_proxy: '/rtc/*' } }
  };
  Object.keys(ROUTES).forEach(function (id) {
    FitConfig.with(UI.scope('admin', 'gw.features')).routeHome(ROUTES[id].modules, '#/' + id + '/routes');
  });

  // MODS are the pages: the module, its page of the config, the label and the menu icon. / 各页：模块、所编辑的配置成员、
  // 标签与菜单图标。
  var MODS = [
    { id: 'gw.streaming', icon: 'play', order: 8, page: 'streaming', member: 'streaming', label: 's.streaming', roles: ['streaming'] },
    { id: 'gw.mediaauth', icon: 'key', order: 9, page: 'media_auth', member: 'media_auth', label: 's.mediaauth', roles: ['media_auth'] },
    { id: 'gw.webrtc', icon: 'radio', order: 10, page: 'webrtc', member: 'webrtc', label: 's.webrtc', roles: ['webrtc.media', 'webrtc.proxy', 'webrtc.turn'] },
    { id: 'gw.tunnel', icon: 'tunnel', order: 11, page: 'tunnel', member: 'tunnel', label: 's.tunnel', roles: ['tunnel.hub', 'tunnel.node', 'tunnel.proxy'] },
    { id: 'gw.llm', icon: 'cpu', order: 12, page: 'llm', member: 'llm', label: 's.llm', roles: ['llm.hub', 'llm.node', 'llm.proxy'] }
  ];

  // PARTS are the listeners a page's member holds, as a listener of the Listeners menu selects one: the tunnel and
  // LLM roles, streaming's ingest ports and WebRTC's TURN, media and proxy. / PARTS 为页面成员所含的监听，供监听菜单
  // 选中其一：隧道与 LLM 各角色、流媒体的接入端口、WebRTC 的 TURN、媒体与代理。
  var PARTS = {
    tunnel: { hub: 1, node: 1, proxy: 1 }, llm: { hub: 1, node: 1, proxy: 1 },
    streaming: { rtmp: 1, rtsp: 1, srt: 1, webrtc: 1 }, webrtc: { turn: 1, media: 1, proxy: 1 }
  };
  function partOf(member) {
    var m = /[?&]part=([A-Za-z0-9_-]+)/.exec(location.hash);
    return m && PARTS[member] && PARTS[member][m[1]] ? m[1] : '';
  }
  function addrOf() {
    var m = /[?&]addr=([^&]*)/.exec(location.hash);
    return m ? decodeURIComponent(m[1]) : '';
  }
  // drawPage draws a feature page: the note that belongs to the member, then its form (and raw tabs, from C.page).
  // With ?part=<listener>, it shows only that part's form, with the listener the menu selected. / drawPage 绘制功能页：
  // 该成员的提示，然后是其表单（及 C.page 的原始标签页）。带 ?part=<监听> 时只显示该部分的表单，以及菜单所选的监听。
  function drawPage(UI, sh, def) {
    var h = UI.h, t = UI.t, C = FitConfig.with(UI);
    var part = partOf(def.member), addr = addrOf();
    var el = sh.page(def.page, part ? t(def.label) + ' · ' + (addr || part) : t(def.label));
    return C.page(el, sh, function (body) {
      if (def.member === 'tunnel' || def.member === 'llm') {
        body.appendChild(h('div.callout.callout--warn', UI.icon('info'), ' ', t('role.note')));
      }
      if (def.member === 'streaming') {
        body.appendChild(h('div.callout', UI.icon('info'), ' ', t('note.streaming'), ' ',
          h('a', { href: '#/gw.streaming/routes' }, t('note.routes'))));
      }
      if (def.roles && def.roles.length) {
        body.appendChild(C.stateBar(def.roles, { part: part }));
      }
      if (part) {
        body.appendChild(h('div.row.row--between', h('span.small.muted', addr ? t('part.addr', { addr: addr }) : ''),
          h('a.small', { href: '#/' + def.id + '/' + def.page }, t('part.all'))));
        body.appendChild(C.subsection(def.member + '.' + part));
      } else {
        body.appendChild(C.section(def.member));
      }
    }, { members: [def.member] });
  }

  // drawRoutes draws a module's routes page: the routes of its handlers, edited in place (I245). / 绘制模块的路由页面：
  // 其处理器的路由，就地编辑（I245）。
  function drawRoutes(UI, sh, id) {
    var h = UI.h, t = UI.t, C = FitConfig.with(UI), r = ROUTES[id];
    var el = sh.page('routes', t(r.label));
    return C.page(el, sh, function (body) {
      body.appendChild(h('div.callout', UI.icon('info'), ' ', t(r.note)));
      body.appendChild(C.routes({
        key: id, modules: r.modules,
        make: function (m) { return { match: { path: [r.paths[m]] }, handler: { module: m } }; }
      }));
    }, { members: ['routes'], rawNote: t('cf.routes.raw') });
  }

  MODS.forEach(function (def) {
    var r = ROUTES[def.id];
    var nav = [FitFeatureOverview.nav(), { id: def.page, icon: def.icon, label: def.label }];
    if (r) nav.push({ id: 'routes', icon: 'route', label: r.label });
    WB.module({
      id: def.id, server: 'admin', roles: def.roles, group: 'gateway', order: def.order, icon: def.icon, label: def.label, words: WORDS,
      nav: nav,
      setup: function (UI, sh) {
        var routes = {};
        // The Overview lists what this feature has configured now, the roles it runs included, each with its state and
        // the page that edits it. / 概览列出该功能当前已配置的内容（含运行中的角色），各含状态与编辑它的页面。
        routes.overview = function () { FitFeatureOverview.render(UI, sh, def.id); };
        routes[def.page] = function () { drawPage(UI, sh, def); };
        if (r) routes.routes = function () { drawRoutes(UI, sh, def.id); };
        return { routes: routes };
      }
    });
  });
})();
