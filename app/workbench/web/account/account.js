// The account module: the signed-in console user's own password, and the console users' passwords. Both pages read
// GET /api/users first, which says who the session belongs to and whether a store keeps the users (store: true): a
// change needs one, because the console users are saved in admin.store, not in the config. Passwords are changed with
// POST /api/account/password (self) and POST /api/users/password (another account); the browser never sees a hash.
// Every console user is an administrator, so a reset changes another account's password at once. The node page reads
// GET /api/node: who this fit is (its node ID, made once and kept in the store or beside the config), its host, the
// versions of fit and fib, and what the API offers a manager.
//
// 账户模块：当前控制台用户的密码，以及各控制台用户的密码。两个页面都先读取 GET /api/users，它给出会话所属用户以及
// 用户是否由 store 保存（store: true）：修改需要 store，因为控制台用户保存在 admin.store 中而非配置里。修改密码使用
// POST /api/account/password（自己）与 POST /api/users/password（其他账户）；浏览器不会看到哈希。每个控制台用户都是
// 管理员，因此重置会立即修改对方账户的密码。节点页读取 GET /api/node：本 fit 是谁（节点 ID，只生成一次，保存在 store 或配置
// 旁的文件中）、主机、fit 与 fib 的版本，以及 API 向管理端提供的能力。
(function () {
  'use strict';

  // [key, en, zh] / [键, 英文, 中文]
  var WORDS = [
    ['m.account', 'Account', '账户'],
    ['n.password', 'My password', '我的密码'], ['n.users', 'Users', '用户'],
    ['pw.who', 'Signed in as {user}.', '当前登录：{user}。'],
    ['pw.current', 'Current password', '当前密码'], ['pw.new', 'New password', '新密码'],
    ['pw.confirm', 'Confirm the new password', '确认新密码'],
    ['pw.hint', 'At most 72 bytes (bcrypt\'s limit). Changing it ends the account\'s other sessions.',
      '最多 72 字节（bcrypt 的限制）。修改后，该账户的其他会话会结束。'],
    ['pw.submit', 'Change password', '修改密码'], ['pw.done', 'Password changed for {user}.', '{user} 的密码已修改。'],
    ['pw.need', 'Enter the current password and the new one.', '请输入当前密码和新密码。'],
    ['pw.mismatch', 'The new passwords do not match.', '两次输入的新密码不一致。'],
    ['store.off', 'Password changes need a store: this fit runs without admin.store, so a changed console password would not be saved. Start fit with admin.store to change passwords here.',
      '修改密码需要 store：本 fit 未配置 admin.store，修改后的控制台密码无法保存。请以 admin.store 启动 fit 后再在此修改密码。'],
    ['u.title', 'Console users', '控制台用户'], ['u.user', 'Username', '用户名'], ['u.you', 'you', '当前'],
    ['u.reset', 'Reset password', '重置密码'], ['u.reset.title', 'Reset the password of {user}', '重置 {user} 的密码'],
    ['u.note', 'Every console user is an administrator: a reset changes that account\'s password at once and ends its sessions.',
      '每个控制台用户都是管理员：重置会立即修改该账户的密码，并结束其会话。'],
    ['u.done', 'Password reset for {user}.', '{user} 的密码已重置。'], ['u.need', 'Enter the new password.', '请输入新密码。'],
    ['u.none', 'No console users.', '没有控制台用户。'],
    ['n.node', 'This node', '本节点'],
    ['nd.title', 'Node', '节点'], ['nd.versions', 'Versions', '版本'], ['nd.config', 'Running config', '运行中的配置'],
    ['nd.api', 'For a manager', '供管理端使用'],
    ['nd.id', 'Node ID', '节点 ID'], ['nd.kept', 'Kept in', '保存位置'],
    ['nd.kept.config', 'the config (admin.node_id)', '配置（admin.node_id）'],
    ['nd.kept.store', 'the store (admin.store)', 'store（admin.store）'],
    ['nd.kept.file', 'a file beside the config', '配置旁的文件'],
    ['nd.kept.memory', 'memory only: a new ID after each restart', '仅内存：每次重启后会生成新的 ID'],
    ['nd.host', 'Host name', '主机名'], ['nd.started', 'Started', '启动时间'], ['nd.uptime', 'Uptime', '运行时长'],
    ['nd.fit', 'fit', 'fit'], ['nd.fib', 'fib', 'fib'], ['nd.go', 'Go and platform', 'Go 与平台'],
    ['nd.version', 'Config version', '配置版本'], ['nd.etag', 'ETag', 'ETag'], ['nd.applied', 'Applied', '应用时间'], ['nd.source', 'Source', '来源'],
    ['nd.roles', 'Roles running', '运行中的角色'], ['nd.noroles', 'none', '无'],
    ['nd.schema', 'Config schema', '配置 schema'], ['nd.caps', 'Capabilities', '能力'],
    ['nd.copy', 'Copy the node ID', '复制节点 ID'],
    ['n.adminapi', 'Admin API', '管理 API'], ['n.apitokens', 'API tokens', 'API 令牌'],
    ['at.tokens', 'API tokens', 'API 令牌'],
    ['api.listen', 'Admin API listener', 'Admin API 监听'],
    ['api.note', 'The API itself listens on admin.address, from the bootstrap config: a change there takes a restart. The encrypted tunnel below is the way to reach it from another host, so that the API can stay on loopback.',
      'Admin API 本身监听 admin.address（来自引导配置），修改它需要重启。下面的加密隧道是从其他主机访问它的方式，使 API 可以只监听回环地址。'],
    ['api.bound', 'Bound', '实际绑定'], ['api.protocol', 'Protocol', '协议'],
    ['api.token', 'Token', '令牌'], ['api.token_required', 'required', '必需'], ['api.token_none', 'not asked for yet', '尚未要求'],
    ['api.tunnel', 'Encrypted tunnel', '加密隧道'],
    ['api.tunnel.note', 'TLS ends here and every request is forwarded to the API\'s own address, after the API token is checked as the API checks it. The API stays on loopback; programs reach it over this encrypted port with the same token.',
      'TLS 在此终止，每个请求在按 API 的方式校验 API 令牌后转发到 API 自己的地址。API 留在回环地址；程序用同一个令牌经这个加密端口访问它。'],
    ['api.enabled', 'Enabled', '启用'],
    ['api.address', 'Listen address', '监听地址'], ['api.address_hint', 'As ":8443"; the API itself stays on 127.0.0.1.', '如 ":8443"；API 本身仍只在 127.0.0.1 上。'],
    ['api.address_need', 'The tunnel needs a listen address, as ":8443".', '隧道需要一个监听地址，如 ":8443"。'],
    ['api.cert', 'Certificate', '证书'],
    ['api.cert.admin', 'the Admin API\'s (admin.cert_file)', 'Admin API 的（admin.cert_file）'],
    ['api.cert.own', 'its own files', '自己的文件'],
    ['api.cert.self', 'self-signed, kept in the store', '自签名，保存在 store'],
    ['api.cert_file', 'Certificate file', '证书文件'], ['api.key_file', 'Key file', '私钥文件'],
    ['api.client_ca', 'Client CA (optional)', '客户端 CA（可选）'],
    ['api.client_ca_hint', 'A PEM file: with it, a client presents a certificate too.', '一个 PEM 文件：设置后客户端还须出示证书。'],
    ['api.max_conns', 'Max connections', '最大连接数'],
    ['api.save', 'Save the tunnel', '保存隧道'], ['api.saved', 'The tunnel is applied', '隧道已应用'],
    ['api.reset', 'Reset to admin.tunnel', '恢复为 admin.tunnel'],
    ['api.reset_q', 'Go back to the bootstrap config\'s admin.tunnel? What is kept here is removed, and the tunnel restarts at once.',
      '恢复为引导配置中的 admin.tunnel？保存在此的设置会被移除，隧道立即重启。'],
    ['api.running', 'running', '运行中'], ['api.off', 'off', '关闭'], ['api.failed', 'not running', '未运行'],
    ['api.source', 'Settings from', '设置来源'],
    ['api.source.config', 'admin.tunnel', 'admin.tunnel'], ['api.source.store', 'the store', 'store'],
    ['api.source.memory', 'memory only: no store keeps them', '仅内存：没有 store 保存'],
    ['api.fingerprint', 'Fingerprint', '指纹'],
    ['api.self_hint', 'Clients pin the self-signed certificate by this SHA-256 fingerprint.', '客户端用这个 SHA-256 指纹固定自签名证书。'],
    ['api.no_store', 'This fit runs without admin.store: the tunnel\'s settings are not saved, and go back to admin.tunnel when fit restarts.',
      '本 fit 未配置 admin.store：隧道的设置不会保存，fit 重启后回到 admin.tunnel。'],
    ['api.need_token', 'The API has no token, so the tunnel cannot be enabled yet: issue one below, or set admin.token_file.',
      'API 还没有令牌，因此暂不能启用隧道：请在下方签发一个，或设置 admin.token_file。'],
    ['api.ask', 'Ask AI about the Admin API', '让 AI 检查管理 API'],
    ['api.ask.msg', 'Why does the Admin API tunnel not work, or how should it be secured?', '管理 API 隧道为什么不工作，或应如何加固？'],
    ['api.tunnel_error', 'The tunnel could not be started: {error}', '隧道无法启动：{error}'],
    ['at.issue', 'New token', '新建令牌'], ['at.issued', 'Token created', '令牌已创建'],
    ['at.name', 'Name', '名称'], ['at.note', 'Note', '备注'], ['at.id', 'ID', 'ID'],
    ['at.created', 'Created', '创建时间'], ['at.expires', 'Expires', '过期时间'], ['at.expiry', 'Expiry', '过期时间'],
    ['at.never', 'never', '永不过期'], ['at.expired', 'expired', '已过期'],
    ['at.last_used', 'Last used', '最近使用'], ['at.unused', 'not since fit started', 'fit 启动以来未使用'],
    ['at.revoke', 'Revoke', '吊销'], ['at.none', 'No API token yet.', '暂无 API 令牌。'],
    ['at.ttl', 'Lifetime', '有效期'], ['at.ttl_hint', 'From now, as 720h or 30d; empty: never expires', '从现在起计算，如 720h 或 30d；留空表示永不过期'],
    ['at.at', 'Or expires at', '或在此时过期'],
    ['at.shown_once', 'This is the only time the token is shown: copy it now. Only a hash of it is kept.',
      '令牌只显示这一次：请立即复制。系统只保存它的哈希。'],
    ['at.revoke_q', 'Revoke token {name}? The programs that use it are refused at their next request.',
      '吊销令牌 {name}？使用它的程序在下一次请求时会被拒绝。'],
    ['at.revoke_last', 'It is the last token, and admin.token_file is not set: the API goes back to accepting loopback clients without a token.',
      '这是最后一个令牌，且未设置 admin.token_file：API 将回到允许本机客户端不带令牌访问的状态。'],
    ['at.revoked', 'Token revoked', '令牌已吊销'], ['at.expiry_saved', 'Expiry changed', '过期时间已修改'],
    ['at.expiry_title', 'Expiry of {name}', '{name} 的过期时间'],
    ['at.usage', 'A token is sent as Authorization: Bearer <token> to the Admin API, and to the cluster management endpoints under /cluster/ on a manager: whoever holds one acts as a cluster-wide administrator, so keep it secret.',
      '令牌以 Authorization: Bearer <token> 发给 Admin API，以及管理端 /cluster/ 下的集群管理端点：持有者等同集群管理员，请妥善保管。'],
    ['at.enforced', 'Every request now needs a token: the one admin.token_file holds, or one from this list.',
      '现在每个请求都必须携带令牌：admin.token_file 中的，或此列表中的。'],
    ['at.open', 'The API has no token yet, so only loopback clients reach it without one. The first token made here asks every request for one.',
      'API 尚无令牌，因此只有本机客户端能不带令牌访问。在此签发第一个令牌后，每个请求都必须携带令牌。'],
    ['at.token_file', 'The token in admin.token_file is accepted too.', 'admin.token_file 中的令牌同样可用。'],
    ['at.no_store', 'This fit runs without admin.store: a token made here is not saved, and stops working when fit restarts.',
      '本 fit 未配置 admin.store：在此签发的令牌不会保存，fit 重启后失效。'],
    ['at.note_text', 'Each token is its own credential, kept by its hash, and can be revoked at any time; a token is shown only when it is made.',
      '每个令牌都是独立凭据，按哈希保存，可随时吊销；令牌只在创建时显示一次。']
  ];

  WB.module({
    id: 'account', server: 'admin', icon: 'users', label: 'm.account', words: WORDS,
    nav: [{ id: 'password', icon: 'key', label: 'n.password' }, { id: 'users', icon: 'users', label: 'n.users' },
      { id: 'apitokens', icon: 'shield', label: 'n.adminapi' }, { id: 'node', icon: 'server', label: 'n.node' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;

      // users reads the console users from the console's own API (scoped to admin): who the session is, whether a
      // store keeps them, and their names. / 从控制台自己的 API（限定在 admin）读取控制台用户：会话用户、是否有 store 保存、用户名。
      function users() { return UI.api('GET', '/api/users'); }

      // storeNotice says why password changes are off. / 说明密码修改为何不可用。
      function storeNotice() { return h('div.callout.callout--warn', UI.icon('info'), ' ', t('store.off')); }
      // errorBox is a hidden error callout. / 隐藏的错误提示。
      function errorBox() { return h('div.callout.callout--danger', { hidden: true }); }
      function showError(box, e) { box.textContent = e && e.message ? e.message : String(e); box.hidden = false; }

      // load reads the users and draws the page with them, or the error of the read. / 读取用户后绘制页面，失败则显示错误。
      function load(el, draw) {
        UI.mount(el, h('div.row', h('span.spinner'), h('span.muted', t('loading'))));
        users().then(function (v) {
          if (!document.body.contains(el)) return;
          draw(el, v || {});
        }, function (e) {
          if (!document.body.contains(el) || (e && e.status === 401)) return;
          UI.mount(el, h('div.callout.callout--danger', e && e.message ? e.message : String(e)));
        });
      }

      // ---- My password / 我的密码 ----
      function passwordPage(el, v) {
        var store = v.store !== false, me = v.user || '';
        var cur = h('input.input', { type: 'password', name: 'current-password', autocomplete: 'current-password', disabled: !store });
        var np = h('input.input', { type: 'password', name: 'new-password', autocomplete: 'new-password', disabled: !store });
        var cf = h('input.input', { type: 'password', name: 'confirm-password', autocomplete: 'new-password', disabled: !store });
        var err = errorBox();
        var btn = h('button.btn.btn--primary', { type: 'submit', disabled: !store }, UI.icon('key'), t('pw.submit'));
        var form = h('form.form.acct-form', {
          onsubmit: function (e) {
            e.preventDefault();
            err.hidden = true;
            if (!store) return;
            if (!cur.value || !np.value) { showError(err, t('pw.need')); return; }
            if (np.value !== cf.value) { showError(err, t('pw.mismatch')); return; }
            // The review lists only that the password changes, never a value. / 审核只列出密码已修改，从不显示值。
            UI.busy(btn, UI.reviewed({ what: t('n.password') + ' · ' + me, changes: [{ path: 'password', kind: 'changed', secret: true }] }, function () {
              return UI.api('POST', '/api/account/password', { current_password: cur.value, password: np.value }).then(function (r) {
                cur.value = ''; np.value = ''; cf.value = '';
                UI.toast(t('pw.done', { user: (r && r.user) || me }));
              }, function (e2) { showError(err, e2); });
            }));
          }
        }, UI.field(t('pw.current'), cur), UI.field(t('pw.new'), np, t('pw.hint')), UI.field(t('pw.confirm'), cf), err,
          h('div.row', btn));
        UI.mount(el, h('div.stack', store ? null : storeNotice(),
          h('div.small.muted', t('pw.who', { user: me })),
          UI.card(t('n.password'), form)));
      }

      function password() {
        var el = sh.page('password', t('n.password'));
        function draw() { load(el, passwordPage); }
        UI.mount(sh.tools, UI.btn(t('refresh'), 'refresh', draw, 'ghost sm'));
        draw();
      }

      // ---- Users / 用户 ----
      // reset opens the modal that sets another account's password. / 打开为其他账户设置密码的弹窗。
      function reset(username) {
        var np = h('input.input', { type: 'password', name: 'new-password', autocomplete: 'new-password' });
        var cf = h('input.input', { type: 'password', name: 'confirm-password', autocomplete: 'new-password' });
        var err = errorBox();
        function save() {
          err.hidden = true;
          if (!np.value) { showError(err, t('u.need')); return false; }
          if (np.value !== cf.value) { showError(err, t('pw.mismatch')); return false; }
          // Reviewed first, the password listed without its value; Back keeps this dialog open.
          // 先审核，密码只列出不显示值；返回编辑时本弹窗保持打开。
          return UI.reviewed({ what: t('u.reset.title', { user: username }), changes: [{ path: 'users[' + username + '].password', kind: 'changed', secret: true }] }, function () {
            return UI.api('POST', '/api/users/password', { username: username, password: np.value }).then(function () {
              UI.toast(t('u.done', { user: username }));
              return true;
            }, function (e) { showError(err, e); return false; });
          }).then(function (r) { return r === undefined ? false : r; });
        }
        UI.modal({
          title: t('u.reset.title', { user: username }),
          body: h('div.stack', h('div.small.muted', t('u.note')),
            UI.field(t('pw.new'), np, t('pw.hint')), UI.field(t('pw.confirm'), cf), err),
          actions: [{ label: t('cancel') }, { label: t('u.reset'), kind: 'primary', onclick: save }]
        });
      }

      function usersPage(el, v) {
        var store = v.store !== false, me = v.user || '', names = v.users || [];
        var table = UI.table([
          { label: t('u.user'), render: function (name) {
            return h('span', h('b', name), name === me ? [' ', UI.badge(t('u.you'), 'primary')] : null);
          } },
          { label: '', cls: 'actions', render: function (name) {
            var title = t('u.reset') + ' ' + name;
            return h('button.btn.btn--ghost.btn--sm', {
              type: 'button', title: title, 'aria-label': title, disabled: !store,
              onclick: function () { reset(name); }
            }, UI.icon('key'), t('u.reset'));
          } }
        ], names, { empty: t('u.none') });
        UI.mount(el, h('div.stack', store ? h('div.callout', UI.icon('info'), ' ', t('u.note')) : storeNotice(),
          UI.card(t('u.title'), h('div.acct-table', table), null, true)));
      }

      function usersList() {
        var el = sh.page('users', t('n.users'));
        function draw() { load(el, usersPage); }
        UI.mount(sh.tools, UI.btn(t('refresh'), 'refresh', draw, 'ghost sm'));
        draw();
      }

      // ---- This node / 本节点 ----
      // when is an RFC 3339 time as the workbench writes times. / 按工作台的格式显示 RFC 3339 时间。
      function when(s) { var ms = Date.parse(s || ''); return isNaN(ms) ? '—' : UI.fmtTime(Math.floor(ms / 1000)); }

      function nodePage(el, n) {
        var kept = ['config', 'store', 'file'].indexOf(n.id_kept) >= 0 ? t('nd.kept.' + n.id_kept) : t('nd.kept.memory');
        var copy = h('button.btn.btn--ghost.btn--icon.btn--sm', { type: 'button', title: t('nd.copy'), 'aria-label': t('nd.copy'),
          onclick: function () { UI.copy(n.id || ''); } }, UI.icon('copy'));
        var roles = n.roles && n.roles.length ? h('span.btn-row', n.roles.map(function (r) { return UI.badge(r); })) : t('nd.noroles');
        var caps = h('span.btn-row', (n.capabilities || []).map(function (c) { return UI.badge(c); }));
        UI.mount(el, h('div.stack',
          UI.card(t('nd.title'), UI.kv([
            [t('nd.id'), h('span.row', h('code.node-id', n.id || '—'), copy)],
            [t('nd.kept'), n.id_kept === 'memory' ? UI.badge(kept, 'warn') : kept],
            [t('nd.host'), n.hostname],
            [t('nd.started'), when(n.started)],
            [t('nd.uptime'), UI.fmtDur(n.uptime_seconds)]
          ])),
          UI.card(t('nd.versions'), UI.kv([
            [t('nd.fit'), h('code', n.fit_version || '—')],
            [t('nd.fib'), h('code', n.fib_version || '—')],
            [t('nd.go'), (n.go_version || '') + ' ' + (n.os || '') + '/' + (n.arch || '')]
          ])),
          UI.card(t('nd.config'), UI.kv([
            [t('nd.version'), String(n.config_version == null ? '' : n.config_version)],
            [t('nd.etag'), h('code', n.config_etag || '—')],
            [t('nd.applied'), when(n.config_applied)],
            [t('nd.source'), n.config_source],
            [t('nd.roles'), roles]
          ])),
          UI.card(t('nd.api'), UI.kv([
            [t('nd.schema'), h('code.node-digest', 'v' + n.schema_version + ' ' + (n.schema_digest || ''))],
            [t('nd.caps'), caps]
          ]))));
      }

      function node() {
        var el = sh.page('node', t('n.node'));
        function draw() {
          UI.mount(el, h('div.row', h('span.spinner'), h('span.muted', t('loading'))));
          UI.api('GET', '/api/node').then(function (v) {
            if (document.body.contains(el)) nodePage(el, v || {});
          }, function (e) {
            if (!document.body.contains(el) || (e && e.status === 401)) return;
            UI.mount(el, h('div.callout.callout--danger', e && e.message ? e.message : String(e)));
          });
        }
        UI.mount(sh.tools, UI.btn(t('refresh'), 'refresh', draw, 'ghost sm'));
        draw();
      }

      // ---- API tokens / API 令牌 ----
      // The Admin API's own tokens (decision 040): the credentials programs send as Authorization: Bearer, to the
      // Admin API and to the cluster management endpoints it serves under /cluster/. GET /api/api-tokens lists them,
      // with whether a store keeps them (store), whether admin.token_file's token is accepted too, and whether every
      // request must carry one (enforced); POST issues one (the token shown this once), PATCH changes an expiry and
      // DELETE revokes one. / Admin API 自己的令牌（决定 040）：程序以 Authorization: Bearer 发送的凭据，用于 Admin API
      // 及其在 /cluster/ 下提供的集群管理端点。GET /api/api-tokens 列出令牌，以及是否有 store 保存（store）、是否也接受
      // admin.token_file（token_file）、是否每个请求都必须带令牌（enforced）；POST 签发（令牌只显示一次），PATCH 修改过期时间，
      // DELETE 吊销。
      var AT = '/api/api-tokens';

      // tokenExpiryFields are the inputs of an expiry: a lifetime or a time; neither, never. read() returns
      // {ttl, expires_at}, or null when both are given. / 过期时间的输入：有效期或时间点；都不填则永不过期。read() 返回
      // {ttl, expires_at}，两者都填时为 null。
      function tokenExpiryFields() {
        var ttl = h('input.input.mono', { placeholder: '30d', autocomplete: 'off', spellcheck: 'false' });
        var at = h('input.input', { type: 'datetime-local' });
        return {
          nodes: h('div.form-row', UI.field(t('at.ttl'), ttl, t('at.ttl_hint')), UI.field(t('at.at'), at)),
          read: function () {
            var v = ttl.value.trim(), when = at.value ? Math.floor(new Date(at.value).getTime() / 1000) : 0;
            if (v && when) { ttl.focus(); return null; }
            return { ttl: v, expires_at: when };
          }
        };
      }

      // filled is r without its empty fields, as a review lists it. / r 去掉空字段，供审核列出。
      function filled(r) {
        var out = {};
        Object.keys(r || {}).forEach(function (k) { if (r[k] !== '' && r[k] !== 0 && r[k] != null) out[k] = r[k]; });
        return out;
      }

      function tokenIssued(is) {
        var code = h('code', { style: { overflowWrap: 'anywhere', userSelect: 'all' } }, is.token);
        UI.modal({
          title: t('at.issued') + ': ' + is.name, wide: true,
          body: h('div.stack', h('div.callout.callout--warn', UI.icon('key'), ' ', t('at.shown_once')),
            h('div.row', { style: { flexWrap: 'nowrap' } }, code, UI.btn(t('copy'), 'copy', function () { UI.copy(is.token); }, 'sm'))),
          actions: [{ label: t('close'), kind: 'primary' }]
        });
      }

      function apiTokenPage(el, changed) {
        var set = {};
        changed = changed || function () {};
        function load() {
          UI.mount(el, h('div.row', h('span.spinner'), h('span.muted', t('loading'))));
          return UI.api('GET', AT).then(function (v) {
            set = v || {};
            draw();
          }, function (e) {
            if (!document.body.contains(el) || (e && e.status === 401)) return;
            UI.mount(el, h('div.callout.callout--danger', e && e.message ? e.message : String(e)));
          });
        }

        function issue() {
          var name = h('input.input', { placeholder: 'ci-deploy', autocomplete: 'off' });
          var note = h('input.input', { autocomplete: 'off' });
          var ex = tokenExpiryFields();
          UI.modal({
            title: t('at.issue'),
            body: h('div.form', h('div.form-row', UI.field(t('at.name'), name), UI.field(t('at.note'), note)), ex.nodes,
              set.store ? null : h('div.callout.callout--warn', UI.icon('info'), ' ', t('at.no_store'))),
            actions: [{ label: t('cancel') }, {
              label: t('at.issue'), kind: 'primary', onclick: function () {
                var e = ex.read();
                if (!name.value.trim()) { name.focus(); return false; }
                if (!e) return false;
                var req = { name: name.value.trim(), note: note.value.trim(), ttl: e.ttl, expires_at: e.expires_at };
                // Reviewed first: the name, note and expiry are all new; its value does not exist yet. / 先审核：
                // 名称、备注与过期时间均为新增，令牌值尚未生成。
                return UI.reviewed({ what: t('at.issue'), after: filled(req) }, function () {
                  return UI.api('POST', AT, req).then(function (is) {
                    load();
                    changed();
                    tokenIssued(is);
                    return true;
                  });
                }).then(function (r) { return r === undefined ? false : r; });
              }
            }]
          });
        }

        function expiry(v) {
          var ex = tokenExpiryFields();
          UI.modal({
            title: t('at.expiry_title', { name: v.name }),
            body: h('div.form', ex.nodes),
            actions: [{ label: t('cancel') }, {
              label: t('save'), kind: 'primary', onclick: function () {
                var e = ex.read();
                if (!e) return false;
                // Reviewed first: the expiry as it is, against the one sent. / 先审核：当前过期时间与提交的过期时间。
                var was = v.expires_at ? { expires_at: v.expires_at } : {};
                return UI.reviewed({ what: t('at.expiry_title', { name: v.name }), before: was, after: filled(e) }, function () {
                  return UI.api('PATCH', AT + '/' + v.id, e).then(function () { UI.toast(t('at.expiry_saved')); load(); changed(); return true; });
                }).then(function (r) { return r === undefined ? false : r; });
              }
            }]
          });
        }

        function revoke(v) {
          var q = t('at.revoke_q', { name: v.name });
          if ((set.tokens || []).length === 1 && !set.token_file) q += ' ' + t('at.revoke_last');
          UI.confirm(q, t('at.revoke'), true).then(function (ok) {
            if (ok) UI.api('DELETE', AT + '/' + v.id).then(function () { UI.toast(t('at.revoked')); load(); changed(); }).catch(UI.fail);
          });
        }

        function draw() {
          var tokens = set.tokens || [];
          var state = h('div.callout', UI.icon('shield'), ' ', t(set.enforced ? 'at.enforced' : 'at.open'),
            set.token_file ? h('div.small.muted', t('at.token_file')) : null);
          var table = UI.table([
            { label: t('at.name'), render: function (v) { return h('div', h('b', v.name), v.note ? h('div.small.muted', v.note) : null); } },
            { label: t('at.id'), render: function (v) { return h('span.mono.small', v.id); } },
            { label: t('at.created'), render: function (v) { return v.created_at ? UI.fmtTime(v.created_at) : '—'; } },
            { label: t('at.expires'), render: function (v) {
              if (!v.expires_at) return h('span.muted', t('at.never'));
              return h('div', UI.fmtTime(v.expires_at), v.expired ? h('div', UI.badge(t('at.expired'), 'danger')) : null);
            } },
            { label: t('at.last_used'), render: function (v) {
              return v.last_used ? h('div', UI.ago(v.last_used), h('div.small.muted.mono', v.last_addr || '')) : h('span.muted', t('at.unused'));
            } },
            { label: '', cls: 'actions', render: function (v) {
              return h('div.btn-row', { style: { justifyContent: 'flex-end' } },
                UI.btn(t('at.expiry'), 'history', function () { expiry(v); }, 'ghost sm'),
                UI.btn(t('at.revoke'), 'trash', function () { revoke(v); }, 'danger sm'));
            } }
          ], tokens, { empty: t('at.none') });
          UI.mount(el, h('div.stack', set.store ? null : h('div.callout.callout--warn', UI.icon('info'), ' ', t('at.no_store')),
            state, UI.card(t('at.tokens'), table, UI.btn(t('at.issue'), 'key', issue, 'primary sm'), true),
            h('div.callout', UI.icon('info'), ' ', t('at.usage'), h('div.small.muted', t('at.note_text')))));
        }

        load();
        return load;
      }

      // ---- the Admin API's listeners / 管理 API 的监听 ----
      // The API's own listener is read here, and the encrypted tunnel is managed here: its settings are kept in the
      // store and applied at once, the certificate's source is chosen, and the page shows where each one is bound.
      // 这里只读显示 API 自己的监听；加密隧道在此管理：设置保存在 store 中并立即生效，可选择证书来源，并显示各自的绑定地址。
      var AA = '/api/admin-api';

      function apiListenerPanel(a) {
        return UI.card(t('api.listen'), h('div.stack',
          UI.kv([
            [t('api.address'), h('code', a.address || '—')],
            [t('api.bound'), h('code', a.bound || '—')],
            [t('api.protocol'), a.tls ? 'https' : 'http'],
            [t('api.token'), a.enforced ? UI.badge(t('api.token_required'), 'ok') : UI.badge(t('api.token_none'), 'info')]
          ]),
          h('div.small.muted', t('api.note'))));
      }

      // tunnelState is the tunnel's settings as the review lists them. / 审核列出的隧道设置。
      function tunnelState(v) {
        return filled({ enabled: v.enabled, address: v.address, cert: v.cert, cert_file: v.cert_file, key_file: v.key_file,
          client_ca_file: v.client_ca_file, max_conns: v.max_conns });
      }

      function adminTunnelPage(el) {
        var st = {};
        function load() {
          UI.mount(el, h('div.row', h('span.spinner'), h('span.muted', t('loading'))));
          return UI.api('GET', AA).then(function (v) {
            st = v || {};
            draw();
          }, function (e) {
            if (!document.body.contains(el) || (e && e.status === 401)) return;
            UI.mount(el, h('div.callout.callout--danger', e && e.message ? e.message : String(e)));
          });
        }

        function draw() {
          var a = st.api || {}, tun = st.tunnel || {};
          var en = h('input', { type: 'checkbox', checked: !!tun.enabled });
          var addr = h('input.input.mono', { value: tun.address || '', placeholder: ':8443', autocomplete: 'off' });
          var cert = h('select.select', ['admin', 'own', 'self'].map(function (k) {
            return h('option', { value: k, selected: (tun.cert || 'admin') === k }, t('api.cert.' + k));
          }));
          var certFile = h('input.input.mono', { value: tun.cert_file || '', autocomplete: 'off' });
          var keyFile = h('input.input.mono', { value: tun.key_file || '', autocomplete: 'off' });
          var ca = h('input.input.mono', { value: tun.client_ca_file || '', autocomplete: 'off' });
          var conns = h('input.input', { type: 'number', min: '1', max: '1024', value: String(tun.max_conns || 16) });
          var own = h('div.form-row', UI.field(t('api.cert_file'), certFile), UI.field(t('api.key_file'), keyFile));
          function syncCert() { own.hidden = cert.value !== 'own'; }
          cert.onchange = syncCert;
          syncCert();

          function req() {
            return { enabled: en.checked, address: addr.value.trim(), cert: cert.value, cert_file: certFile.value.trim(),
              key_file: keyFile.value.trim(), client_ca_file: ca.value.trim(), max_conns: parseInt(conns.value, 10) || 0 };
          }
          function save() {
            var r = req();
            if (r.enabled && !r.address) { addr.focus(); UI.fail(t('api.address_need')); return false; }
            if (r.enabled && !a.enforced) { UI.fail(t('api.need_token')); en.focus(); return false; }
            if (r.cert === 'own' && (!r.cert_file || !r.key_file)) { certFile.focus(); return false; }
            return UI.reviewed({ what: t('api.tunnel'), before: tunnelState(tun), after: filled(r) }, function () {
              return UI.api('PUT', AA + '/tunnel', r).then(function (v) {
                st = v || st;
                draw();
                UI.toast(t('api.saved'));
                return true;
              }, function (e) { UI.fail(e); return false; });
            }).then(function (x) { return x === undefined ? false : x; });
          }
          function reset() {
            UI.confirm(t('api.reset_q'), t('api.reset'), true).then(function (ok) {
              if (!ok) return;
              UI.api('DELETE', AA + '/tunnel').then(function (v) { st = v || st; draw(); }, UI.fail);
            });
          }
          var status = tun.running ? UI.badge(t('api.running'), 'ok', true) : (tun.enabled ? UI.badge(t('api.failed'), 'danger') : UI.badge(t('api.off'), 'info'));
          // The API's own address is admin.address, which the assistant must not be sent: the answer's copy
          // blanks it. / API 自己的地址是 admin.address，不能发给助手：发送的副本将其清空。
          function askState() {
            var v = JSON.parse(JSON.stringify(st || {}));
            if (v.api) { v.api.address = ''; v.api.bound = ''; }
            return { admin_api: v };
          }
          var ask = window.FitAI && FitAI.askButton ? FitAI.askButton(function () {
            return { skill: 'admin-api-access', message: t('api.ask.msg'), selection: askState() };
          }, { label: t('api.ask') }) : null;
          var rows = [
            [t('api.source'), t('api.source.' + (tun.source || 'config'))],
            [t('api.bound'), h('code', tun.bound || '—')],
            [t('api.cert'), t('api.cert.' + (tun.cert || 'admin'))]
          ];
          if (tun.fingerprint) rows.push([t('api.fingerprint'), h('code.small', tun.fingerprint)]);
          var notes = h('div.stack',
            st.store ? null : h('div.callout.callout--warn', UI.icon('info'), ' ', t('api.no_store')),
            tun.error ? h('div.callout.callout--danger', UI.icon('alert'), ' ', t('api.tunnel_error', { error: tun.error })) : null,
            tun.fingerprint ? h('div.callout', UI.icon('shield'), ' ', t('api.self_hint')) : null);
          var body = h('div.stack',
            notes,
            h('div.row', { style: { gap: '12px' } }, status, ask),
            h('div.small.muted', t('api.tunnel.note')),
            h('div.form',
              h('label.check', en, ' ', t('api.enabled')),
              h('div.form-row', UI.field(t('api.address'), addr, t('api.address_hint')), UI.field(t('api.max_conns'), conns)),
              h('div.form-row', UI.field(t('api.cert'), cert)),
              own,
              UI.field(t('api.client_ca'), ca, t('api.client_ca_hint'))),
            UI.kv(rows),
            h('div.row', UI.btn(t('api.save'), 'save', save, 'primary'), UI.btn(t('api.reset'), 'history', reset, 'ghost')));
          UI.mount(el, h('div.stack', apiListenerPanel(a), UI.card(t('api.tunnel'), body)));
        }

        load();
        return load;
      }

      function apiTokens() {
        var el = sh.page('apitokens', t('n.adminapi'));
        var listeners = h('div'), tokens = h('div');
        UI.mount(el, h('div.stack', listeners, tokens));
        var loadListeners = adminTunnelPage(listeners);
        var loadTokens = apiTokenPage(tokens, loadListeners);
        UI.mount(sh.tools, UI.btn(t('refresh'), 'refresh', function () { loadListeners(); loadTokens(); }, 'ghost sm'));
      }

      return { routes: { password: password, users: usersList, apitokens: apiTokens, node: node } };
    }
  });
})();
