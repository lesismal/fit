// The WebDAV page (I239): the config's webdav routes, each with the addresses Finder, Windows Explorer, Linux and rclone
// mount it at; a wizard that shares a directory, writing a basic_auth + webdav route into the config's shared draft, for
// the page's save bar (and its review) to save; the webdav routes' own form, to edit a share in place (I245); and, from the Admin API, what each served root holds and did (GET
// /api/webdav) and its locks (GET /api/webdav/locks), a lock that a crashed client left removed by hand (DELETE
// /api/webdav/locks/{token}). Passwords are hashed by POST /api/hash-password: the config keeps bcrypt hashes only.
// Shown when the binary was built with the webdav handler. Needs ui.js, workbench.js and config.js.
//
// WebDAV 页面（I239）：配置中的 webdav 路由，及其在 Finder、Windows 资源管理器、Linux 和 rclone 中的挂载地址；“共享目录”
// 向导，把 basic_auth + webdav 路由写入配置的共享草稿，由页面的保存栏（及其审核）保存；webdav 路由自己的表单，就地编辑共享（I245）；以及来自 Admin API 的各服务根目录的
// 状态与计数（GET /api/webdav）和锁（GET /api/webdav/locks），崩溃客户端留下的锁可以手动移除（DELETE
// /api/webdav/locks/{token}）。密码由 POST /api/hash-password 哈希：配置只保存 bcrypt 哈希。二进制带有 webdav 处理器时才显示。
// 依赖 ui.js、workbench.js 与 config.js。
(function () {
  'use strict';

  // [key, en, zh] / [键, 英文, 中文]
  var WORDS = [
    ['m.webdav', 'WebDAV', 'WebDAV'],
    ['w.note', 'Share a directory over WebDAV, for Finder, Windows Explorer, Linux file managers, rclone and sync apps to mount. Each share is a route with the webdav handler, edited on this page.',
      '通过 WebDAV 共享目录，供 Finder、Windows 资源管理器、Linux 文件管理器、rclone 和同步类应用挂载。每个共享是一条使用 webdav 处理器的路由，就在本页编辑。'],
    ['w.shares', 'Shares in the config', '配置中的共享'], ['w.none', 'No route serves WebDAV yet.', '还没有提供 WebDAV 的路由。'],
    ['w.add', 'Share a directory', '共享目录'], ['w.edit', 'Edit', '编辑'],
    ['w.form', 'Share settings', '共享设置'], ['w.form.add', 'Add share route', '添加共享路由'],
    ['w.route', 'Route', '路由'], ['w.root', 'Directory', '目录'], ['w.access', 'Access', '访问'], ['w.mount', 'Mount', '挂载'],
    ['w.open', 'Anyone who reaches it can change files', '任何能访问到的人都可以修改文件'],
    ['w.anyRead', 'Anyone, read-only', '任何人，只读'],
    ['w.users', '{n} users', '{n} 个用户'], ['w.auth', 'signed in by {m}', '由 {m} 认证'],
    ['w.readonly', 'read-only', '只读'], ['w.userdirs', 'a directory per user', '每用户一个目录'],
    ['w.library', 'media library {n}', '媒体库 {n}'],
    ['w.addresses', 'Mount addresses', '挂载地址'],
    ['w.addr.note', 'Built from the route and its listener; behind a proxy or another name, use the address clients reach. Windows takes Basic sign-in over HTTPS only.',
      '由路由及其监听推算；若经过代理或使用其他域名，请改用客户端实际访问的地址。Windows 只在 HTTPS 下接受 Basic 认证。'],
    ['w.a.url', 'URL (browsers, Cyberduck, sync apps)', 'URL（浏览器、Cyberduck、同步类应用）'],
    ['w.a.finder', 'macOS Finder: Go → Connect to Server', 'macOS Finder：前往 → 连接服务器'],
    ['w.a.windows', 'Windows Explorer: Map network drive', 'Windows 资源管理器：映射网络驱动器'],
    ['w.a.linux', 'Linux file managers (GNOME, KDE)', 'Linux 文件管理器（GNOME、KDE）'],
    ['w.a.davfs', 'Linux davfs2', 'Linux davfs2'], ['w.a.rclone', 'rclone', 'rclone'],
    ['z.title', 'Share a directory', '共享目录'],
    ['z.root', 'Directory on this host', '本机上的目录'], ['z.root.hint', 'It must exist. Nothing outside it is reachable.', '目录须已存在，其外的内容无法访问。'],
    ['z.path', 'URL path', 'URL 路径'], ['z.host', 'Host name (optional)', '主机名（可选）'],
    ['z.host.hint', 'Serve it only for this name, as dav.example.com; every name when left empty.', '只为该域名提供，如 dav.example.com；留空则不限。'],
    ['z.listener', 'Listener', '监听'], ['z.anyListener', 'Every listener', '所有监听'],
    ['z.who', 'Who may use it', '谁可以使用'], ['z.who.users', 'The users listed here, with a password', '下面列出的用户（需要密码）'],
    ['z.who.anyone', 'Anyone who reaches it, without signing in', '任何能访问到的人，无需登录'],
    ['z.anyone.warn', 'Without sign-in, anyone who reaches the address can read the files, and change them unless the share is read-only: only for a trusted network.',
      '不需要登录时，任何能访问该地址的人都能读取文件，且在共享不是只读时能修改文件：只适用于可信网络。'],
    ['z.user', 'User', '用户'], ['z.password', 'Password', '密码'], ['z.ro', 'Read-only', '只读'], ['z.addUser', 'Add a user', '添加用户'],
    ['z.userdirs', 'Give each user a directory of their own, directory/<user>, made on their first visit', '每个用户一个自己的目录（目录/<用户名>），首次访问时创建'],
    ['z.readonly', 'Read-only for everyone', '所有人只读'],
    ['z.ok', 'Add the route', '添加路由'],
    ['z.e.root', 'Name the directory.', '请填写目录。'], ['z.e.path', 'The URL path starts with / and is not / alone.', 'URL 路径须以 / 开头，且不能只是 /。'],
    ['z.e.users', 'List at least one user with a password.', '请至少列出一个带密码的用户。'],
    ['z.e.user', 'User names may not be empty, repeat or hold a colon.', '用户名不能为空、重复或包含冒号。'],
    ['z.e.taken', 'Another route already matches {p}.', '已有路由匹配 {p}。'],
    ['z.hashing', 'Hashing the passwords…', '正在哈希密码…'],
    ['z.added', 'The route is added to the draft: review it and save.', '路由已加入草稿：请审核并保存。'],
    ['r.title', 'Running', '运行中'], ['r.loading', 'Reading what the shares do…', '正在读取共享的状态…'],
    ['r.failed', 'What the shares do could not be read: {e}', '无法读取共享的状态：{e}'],
    ['r.none', 'No webdav route runs. A share added here runs once the config is saved.', '没有正在运行的 webdav 路由。在此添加的共享在配置保存后运行。'],
    ['r.handlers', 'Routes', '路由数'], ['r.locks', 'Locks', '锁'], ['r.requests', 'Requests', '请求'],
    ['r.redis', 'Shared in Redis by every instance serving the directory (shared_locks)', '由服务该目录的所有实例共享于 Redis（shared_locks）'],
    ['r.up', 'Uploaded', '上传'], ['r.down', 'Downloaded', '下载'], ['r.puts', 'Uploads ok / failed', '上传成功 / 失败'],
    ['r.busy', 'Refused, disk busy', '磁盘繁忙拒绝'],
    ['l.title', 'Locks', '锁'], ['l.none', 'No locks are held.', '当前没有锁。'],
    ['l.path', 'Path', '路径'], ['l.who', 'Held by', '持有者'], ['l.kind', 'Kind', '类型'], ['l.until', 'Until', '到期'],
    ['l.forever', 'until unlocked', '直到解锁'], ['l.anon', 'anonymous', '匿名'],
    ['l.unlock', 'Remove', '移除'],
    ['l.ask', 'Is this lock on {p} stale? Who holds it, and does the client still hold it?', '这个 {p} 上的锁是否已失效？谁持有它，其客户端是否还在？'],
    ['r.ask', 'Why is the WebDAV share {root} refusing clients or uploads?', 'WebDAV 共享 {root} 为什么拒绝客户端或上传？'],
    ['l.q', 'Remove the lock on {p}? A client that still holds it can then lose changes another client makes meanwhile.',
      '移除 {p} 上的锁？仍持有该锁的客户端可能因此丢失其他客户端在此期间所做的修改。'],
    ['l.done', 'The lock is removed.', '锁已移除。']
  ];

  // AUTH are the middleware that authenticate a route's callers. / 认证路由调用者的中间件。
  var AUTH = ['basic_auth', 'forward_auth', 'jwt', 'client_cert'];

  function isWebDAV(r) { return r && r.handler && r.handler.module === 'webdav'; }

  // askOf is the Ask AI button of a spec, or null while the assistant is off for this user. / spec 的问 AI 按钮；本用户的
  // 助手关闭时为 null。
  function askOf(spec, o) { return window.FitAI && FitAI.askButton ? FitAI.askButton(spec, o) : null; }

  // prefixOf is the URL path a webdav route serves under: its prefix param, or the part of its paths before *. / webdav
  // 路由的 URL 路径：其 prefix 参数，或其路径中 * 之前的部分。
  function prefixOf(r) {
    var p = (r.handler.params || {}).prefix;
    if (p) return p.replace(/\/+$/, '') || '/';
    var paths = (r.match && r.match.path) || [];
    var out = null;
    for (var i = 0; i < paths.length; i++) {
      var q = paths[i].replace(/\*$/, '').replace(/\/+$/, '');
      if (out !== null && q !== out) return '/';
      out = q;
    }
    return out || '/';
  }

  // listenerOf returns the listener a route is served on: the first it names, or the first HTTP one. / 路由所在的监听：
  // 其指定的第一个，或第一个 HTTP 监听。
  function listenerOf(draft, r) {
    var ls = draft.listeners || [];
    var named = r.listeners && r.listeners.length ? r.listeners[0] : null;
    for (var i = 0; i < ls.length; i++) {
      if (named ? ls[i].name === named : !(ls[i].protocols || []).every(function (p) { return p === 'tcp' || p === 'udp' || p === 'socks'; })) return ls[i];
    }
    return null;
  }

  // addresses returns the mount addresses of a webdav route: [label key, text]. / webdav 路由的挂载地址：[标签键, 文本]。
  function addresses(draft, r) {
    var l = listenerOf(draft, r);
    var tls = !!(l && l.tls) || !!draft.auto_https;
    var port = l ? (/:(\d+)$/.exec(l.address || '') || [])[1] : '';
    var hosts = ((r.match && r.match.host) || []).filter(function (x) { return x.indexOf('*') < 0; });
    var host = hosts[0] || location.hostname;
    var std = tls ? '443' : '80';
    var hp = host + (port && port !== std ? ':' + port : '');
    var path = prefixOf(r);
    var dir = path === '/' ? '/' : path + '/';
    var url = (tls ? 'https://' : 'http://') + hp + encodeURI(dir);
    var unc = '\\\\' + host + (tls ? '@SSL' : '') + (port && port !== std ? '@' + port : '') + (path === '/' ? '\\DavWWWRoot' : path.replace(/\//g, '\\'));
    return [
      ['w.a.url', url], ['w.a.finder', url], ['w.a.windows', unc],
      ['w.a.linux', (tls ? 'davs://' : 'dav://') + hp + encodeURI(dir)],
      ['w.a.davfs', 'sudo mount -t davfs ' + url + ' /mnt/dav'],
      ['w.a.rclone', 'rclone config create dav webdav url=' + url + ' vendor=other']
    ];
  }

  // bytes formats a size in bytes. / 以字节格式化大小。
  function bytes(n) {
    if (!n) return '0 B';
    var u = ['B', 'KiB', 'MiB', 'GiB', 'TiB'], i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return (i ? n.toFixed(1) : n) + ' ' + u[i];
  }

  // The webdav routes are edited here: their problems link here, and so do the Engine menu's links. / webdav 路由在本页
  // 编辑：其问题链接与引擎菜单的链接都指向这里。
  FitConfig.with(UI.scope('admin', 'gw.webdav')).routeHome(['webdav'], '#/gw.webdav/webdav');

  WB.module({
    id: 'gw.webdav', server: 'admin', roles: ['webdav'], group: 'gateway', order: 7, icon: 'disk', label: 'm.webdav', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'webdav', icon: 'disk', label: 'm.webdav' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;

      // addressList shows a route's mount addresses, each with a copy button. / 显示路由的挂载地址，各带复制按钮。
      function addressList(draft, r) {
        return h('div.stack', h('div.muted.small', t('w.addr.note')), UI.kv(addresses(draft, r).map(function (a) {
          return [t(a[0]), h('span', h('code.small', a[1]), ' ', UI.btn('', 'copy', function () { UI.copy(a[1]); }, 'ghost sm icon'))];
        })));
      }

      function showAddresses(draft, r) {
        UI.modal({ title: t('w.addresses') + ' — ' + prefixOf(r), wide: true, body: addressList(draft, r) });
      }

      // accessOf says who may use a route: its auth middleware and users, or a warning. / 说明谁可以使用一条路由。
      function accessOf(r) {
        var p = r.handler.params || {};
        var ro = p.read_only || !!p.library;
        var mws = (r.middleware || []).filter(function (m) { return AUTH.indexOf(m.module) >= 0; });
        var out = [];
        if (!mws.length) {
          out.push(ro ? UI.badge(t('w.anyRead'), 'warn') : UI.badge(t('w.open'), 'danger'));
        } else {
          mws.forEach(function (m) {
            var users = m.module === 'basic_auth' ? ((m.params || {}).users || []).length : 0;
            out.push(UI.badge(users ? t('w.users', { n: users }) : t('w.auth', { m: m.module }), 'ok'));
          });
        }
        if (ro) out.push(' ', UI.badge(t('w.readonly')));
        if (p.user_dirs) out.push(' ', UI.badge(t('w.userdirs'), 'info'));
        return h('span', out);
      }

      // wizard asks for a share and adds its route to the draft. / 向导：询问共享设置并把路由加入草稿。
      function wizard(C, redraw) {
        var draft = C.draft;
        var root = UI.fillable(h('input.input', { placeholder: '/srv/dav' }));
        var path = UI.fillable(h('input.input', { placeholder: '/dav', value: '/dav' }));
        var host = h('input.input', { placeholder: 'dav.example.com' });
        var listener = h('select.select', h('option', { value: '' }, t('z.anyListener')),
          (draft.listeners || []).map(function (l) { return h('option', { value: l.name }, l.name + ' (' + l.address + (l.tls ? ', TLS' : '') + ')'); }));
        var whoUsers = h('input', { type: 'radio', name: 'dav-who', checked: true });
        var whoAnyone = h('input', { type: 'radio', name: 'dav-who' });
        var userDirs = h('input', { type: 'checkbox' });
        var readOnly = h('input', { type: 'checkbox' });
        var rows = h('div.stack');
        var warn = h('div.callout.callout--warn', { hidden: true }, UI.icon('alert'), ' ', t('z.anyone.warn'));
        var error = h('div.callout.callout--danger', { hidden: true });
        var status = h('div.muted.small');

        function addRow() {
          var u = h('input.input', { placeholder: t('z.user'), autocomplete: 'off' });
          var pw = h('input.input', { type: 'password', placeholder: t('z.password'), autocomplete: 'new-password' });
          var ro = h('input', { type: 'checkbox' });
          var row = h('div.dv-user', u, pw, h('label.dv-check', ro, ' ', t('z.ro')),
            UI.btn('', 'x', function () { row.remove(); }, 'ghost sm icon'));
          row.fields = { user: u, password: pw, ro: ro };
          rows.appendChild(row);
        }
        addRow();
        var users = h('div.stack', rows, UI.btn(t('z.addUser'), 'plus', addRow, 'ghost sm'));
        function who() {
          users.hidden = !whoUsers.checked;
          userDirs.parentNode.hidden = !whoUsers.checked;
          warn.hidden = whoUsers.checked;
        }
        whoUsers.onchange = whoAnyone.onchange = who;

        var body = h('div.stack',
          UI.field(t('z.root'), root, t('z.root.hint')),
          UI.field(t('z.path'), path),
          UI.field(t('z.host'), host, t('z.host.hint')),
          UI.field(t('z.listener'), listener),
          h('div.field', h('span.field__label', t('z.who')),
            h('label.dv-check', whoUsers, ' ', t('z.who.users')), h('label.dv-check', whoAnyone, ' ', t('z.who.anyone'))),
          users, warn,
          h('label.dv-check', userDirs, ' ', t('z.userdirs')),
          h('label.dv-check', readOnly, ' ', t('z.readonly')),
          error, status);
        who();

        function fail(msg) { error.textContent = msg; error.hidden = false; return false; }

        UI.modal({
          title: t('z.title'), wide: true, body: body,
          actions: [{ label: t('cancel') }, {
            label: t('z.ok'), kind: 'primary', onclick: function () {
              error.hidden = true;
              var dir = root.value.trim();
              var p = path.value.trim().replace(/\/+$/, '');
              if (!dir) return fail(t('z.e.root'));
              if (!/^\/[^*?]*$/.test(p) || p === '') return fail(t('z.e.path'));
              var taken = (draft.routes || []).some(function (r) {
                var paths = (r.match && r.match.path) || [];
                return paths.indexOf(p) >= 0 || paths.indexOf(p + '/*') >= 0;
              });
              if (taken) return fail(t('z.e.taken', { p: p }));
              var list = [];
              if (whoUsers.checked) {
                var seen = {};
                var bad = false;
                [].forEach.call(rows.children, function (row) {
                  var f = row.fields, u = f.user.value.trim();
                  if (!u && !f.password.value) return;
                  if (!u || seen[u] || u.indexOf(':') >= 0) bad = true;
                  seen[u] = true;
                  list.push({ user: u, password: f.password.value, ro: f.ro.checked });
                });
                if (bad) return fail(t('z.e.user'));
                if (!list.length || list.some(function (x) { return !x.password; })) return fail(t('z.e.users'));
              }
              status.textContent = list.length ? t('z.hashing') : '';
              // One at a time: the Admin API makes two at once at most. / 逐个哈希：Admin API 同时最多处理两个。
              var hashed = [];
              var chain = Promise.resolve();
              list.forEach(function (x) {
                chain = chain.then(function () {
                  return UI.api('POST', '/api/hash-password', { password: x.password }).then(function (r) {
                    hashed.push({ username: x.user, password_hash: r.hash });
                  });
                });
              });
              return chain.then(function () {
                var params = { root: dir };
                if (readOnly.checked) params.read_only = true;
                if (whoUsers.checked && userDirs.checked) params.user_dirs = true;
                var ro = list.filter(function (x) { return x.ro; }).map(function (x) { return x.user; });
                if (ro.length && !readOnly.checked) params.read_only_users = ro;
                var name = 'webdav' + p.replace(/[^A-Za-z0-9]+/g, '-').replace(/-+$/, '');
                var route = { name: name, match: { path: [p, p + '/*'] } };
                if (host.value.trim()) route.match.host = [host.value.trim()];
                if (listener.value) route.listeners = [listener.value];
                if (hashed.length) route.middleware = [{ module: 'basic_auth', params: { users: hashed } }];
                route.handler = { module: 'webdav', params: params };
                if (!draft.routes) draft.routes = [];
                draft.routes.push(route);
                C.changed();
                UI.toast(t('z.added'));
                redraw();
                showAddresses(draft, route);
              }, function (e) {
                status.textContent = '';
                return fail(e && e.message ? e.message : String(e));
              });
            }
          }]
        });
      }

      // running draws GET /api/webdav and the locks. / 绘制 GET /api/webdav 与锁。
      function running(box) {
        UI.mount(box, h('div.muted', t('r.loading')));
        Promise.all([UI.api('GET', '/api/webdav'), UI.api('GET', '/api/webdav/locks')]).then(function (rs) {
          var shares = rs[0] || [], locks = rs[1] || [];
          if (!shares.length) { UI.mount(box, h('div.muted', t('r.none'))); return; }
          var sum = function (m) { return Object.keys(m || {}).reduce(function (n, k) { return n + m[k]; }, 0); };
          var stats = UI.table([
            { label: t('w.root'), render: function (s) { return h('code.small', s.root); } },
            { label: t('r.handlers'), cls: 'num', render: function (s) { return s.handlers; } },
            { label: t('r.locks'), cls: 'num', render: function (s) {
              var n = s.locks + ' / ' + s.max_locks;
              return s.locks_in === 'redis' ? h('span', { title: t('r.redis') }, n, ' ', UI.badge('Redis', 'info')) : n;
            } },
            { label: t('r.requests'), cls: 'num', render: function (s) {
              return h('span', { title: Object.keys(s.requests || {}).map(function (k) { return k + ' ' + s.requests[k]; }).join(', ') }, UI.fmtNum(sum(s.requests)));
            } },
            { label: t('r.up'), cls: 'num', render: function (s) { return bytes(s.uploaded_bytes); } },
            { label: t('r.down'), cls: 'num', render: function (s) { return bytes(s.downloaded_bytes); } },
            { label: t('r.puts'), cls: 'num', render: function (s) { return h('span', s.puts, ' / ', s.puts_failed ? UI.badge(String(s.puts_failed), 'warn') : '0'); } },
            { label: t('r.busy'), cls: 'num', render: function (s) { return s.overloaded ? UI.badge(String(s.overloaded), 'danger') : '0'; } },
            { label: '', cls: 'num', render: function (s) {
              return askOf({ skill: 'webdav-setup', message: t('r.ask', { root: s.root }), selection: s }, { label: false });
            } }
          ], shares);
          var lockTable = UI.table([
            { label: t('l.path'), render: function (l) { return h('span', h('code.small', l.path), shares.length > 1 ? h('div.muted.small', l.root) : null); } },
            { label: t('l.who'), render: function (l) {
              var owner = (l.owner || '').replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim();
              return h('span', l.principal || h('span.muted', t('l.anon')), owner ? h('div.muted.small', owner) : null);
            } },
            { label: t('l.kind'), render: function (l) { return h('span.small', l.scope + ', depth ' + l.depth); } },
            { label: t('l.until'), render: function (l) { return l.expires ? h('span.small', UI.fmtTime(Math.floor(Date.parse(l.expires) / 1000))) : h('span.muted.small', t('l.forever')); } },
            { label: '', cls: 'num', render: function (l) {
              return askOf({ skill: 'webdav-setup', message: t('l.ask', { p: l.path }), inputs: { path: l.path }, selection: l }, { label: false });
            } },
            { label: '', cls: 'num', render: function (l) {
              var b = UI.btn(t('l.unlock'), 'trash', function () {
                UI.confirm(t('l.q', { p: l.path }), t('l.unlock'), true).then(function (ok) {
                  if (!ok) return;
                  return UI.busy(b, UI.api('DELETE', '/api/webdav/locks/' + encodeURIComponent(l.token))).then(function () {
                    UI.toast(t('l.done'));
                    running(box);
                  });
                }).catch(UI.fail);
              }, 'ghost sm');
              return UI.readOnly() ? null : b;
            } }
          ], locks, { empty: t('l.none') });
          UI.mount(box, h('div.stack', stats, h('h3.lg-sec', t('l.title')), lockTable));
        }).catch(function (e) {
          UI.mount(box, h('div.callout.callout--danger', t('r.failed', { e: e.message || String(e) })));
        });
      }

      function page() {
        var C = FitConfig.with(UI);
        var el = sh.page('webdav', t('m.webdav'));
        C.page(el, sh, function (body) {
          var draft = C.draft;
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('w.note')));
          var list = (draft.routes || []).map(function (r, i) { return { r: r, i: i }; }).filter(function (x) { return isWebDAV(x.r); });
          var add = UI.readOnly() ? null : UI.btn(t('w.add'), 'plus', function () { wizard(C, function () { C.redraw(); }); }, 'primary sm');
          body.appendChild(UI.card(t('w.shares'), UI.table([
            { label: t('w.route'), render: function (x) {
              return h('span', h('b', prefixOf(x.r)), x.r.name ? h('div.muted.small', x.r.name) : null,
                x.r.match && x.r.match.host ? h('div.muted.small', x.r.match.host.join(', ')) : null);
            } },
            { label: t('w.root'), render: function (x) {
              var p = x.r.handler.params || {};
              return p.library ? UI.badge(t('w.library', { n: p.library }), 'info') : h('code.small', p.root || '');
            } },
            { label: t('w.access'), render: function (x) { return accessOf(x.r); } },
            { label: '', cls: 'num', render: function (x) {
              return h('span', UI.btn(t('w.mount'), 'link', function () { showAddresses(draft, x.r); }, 'ghost sm'), ' ',
                UI.btn(t('w.edit'), 'edit', function () { C.reveal('routes[' + x.i + ']'); }, 'ghost sm'));
            } }
          ], list, { empty: t('w.none') }), add, true));
          body.appendChild(UI.card(t('w.form'), C.routes({
            key: 'webdav', modules: ['webdav'], addLabel: t('w.form.add'), empty: t('w.none'),
            make: function () {
              // Read-only until a sign-in is added: a share open to anyone who reaches it never starts writable.
              // 添加认证之前只读：任何人都能访问的共享不会一开始就可写。
              return { match: { path: ['/dav', '/dav/*'] }, handler: { module: 'webdav', params: { root: '/srv/dav', read_only: true } } };
            },
            chips: function (r) { return [h('b', prefixOf(r)), ' ', accessOf(r)]; }
          }), null, true));
          var box = h('div');
          body.appendChild(UI.card(t('r.title'), box, UI.btn('', 'refresh', function () { running(box); }, 'ghost sm icon'), true));
          running(box);
        }, { members: ['routes'], rawNote: t('cf.routes.raw') });
      }

      return { routes: { 'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.webdav'); }, 'webdav': page } };
    }
  });
})();
