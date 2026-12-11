// The workbench: a login, then a menu on the left whose first level is the modules themselves — the gateway's global
// pages, the account pages, the protocol and feature modules, the tunnel's and the LLM feature's roles — each module's
// pages as its second level, and the page picked on the right. A module is shown when the console serves its server
// module (GET /api/workbench lists them): admin.console serves the config's own and every role's running beside it, a
// role's own console only that role's. Needs ui.js.
//
// A module registers itself with WB.module(def):
//   id      the module's ID, the first part of its pages' URLs: #/<id>/<route>
//   server  the server module whose API it calls, /api/m/<server>/; id when left out
//   group   where it sorts in the menu when RANK does not name its id: tunnel or llm sort their roles by order,
//           anything else sorts last
//   order   its place in its group (the roles of a group sort by it; RANK names the menu's first modules instead)
//   icon, label (a key of its words, or of UI's)
//   tag     a key of its words: the small tag under its menu label (a module may also be named in TAGS instead)
//   words   [[key, en, zh], ...], or i18n {en: {key: text}, 'zh-CN': {...}}: its words, which its UI.t looks up first
//   nav     its pages in the menu: [{id, icon, label (a key)}, ...], one page making the module a leaf; or a function
//           returning such an array, called again whenever the menu is rebuilt (WB.refreshMenu), whose labels, tags
//           and kids are text already (the module words them itself). A nav item may instead be an external link
//           ({label, href, icon?}) to a page of another module, or a collapsible node ({id, label, tag?, kids:
//           [{label, href?, icon?, count?, title?}]}) whose children are third-level links (a kid without href is a
//           muted row). A module with one page, or one external link, is a leaf. A node or a kid may carry ask, an Ask
//           AI spec (ai/ask.js, I128): its row then has the assistant's button, shown while the assistant may be asked.
//   setup(UI, sh) → {routes: {'route/:param': fn(params)}, fallback} or a Promise of it. Called once, on the
//           module's first visit. UI is the library scoped to the module; sh.page(navId, title, crumb) marks the
//           menu item, sets the title and returns the emptied content element, and sh.tools is the top bar's tools.
//   boot(UI)  optional: called once after the shell is built; its promise may do async work and then WB.refreshMenu.
//   topbar(UI, shell) optional: called each time the shell is built; what it returns goes in the top bar beside the
//           preferences, on every page, and shell is the shell's root, for a panel beside the pages (the assistant's).
//   managerOnly  optional: a module of the manager's own (the account pages), never drawn against a member.
//   under    optional: the id of the feature config module this module belongs to (a tunnel or LLM role, e.g. tunnel.hub
//            under gw.tunnel). It is then no menu entry of its own: its pages hang under that module's entry, below its
//            own pages, and the feature config's Overview page lists it while it runs. Its routes are reached as before.
//   hidden   optional: the module has pages but no menu entry of its own; another module's pages link them, as General
//            config's JSON, Consistency, Config history and Logs, whose pages are the modules' own. Its URL still opens.
//   roles    optional: the roles (fit's app roles, as llm.hub or sync) the module's pages need; the module is shown
//           only when the binary was built with one of them, as GET /api/workbench's built lists (a server that
//           sends no list shows it), so a fit built -without app/standard shows no LLM, tunnel or sync page.
//   badge()   optional: {text, kind ('danger', 'warn' or ''), title} or null, drawn on the module's menu row; called
//           again on every rebuild (WB.refreshMenu), as the Cluster menu's count of alerts firing (I147).
//
// The node switcher (I143): a page whose URL has ?node=<member> is drawn against that member of the manager, its
// modules' requests passed on by the manager (UI.target()). The menu is then the member's modules the manager opens
// (GET /api/n/<member>/workbench), without the manager's own, and WB.frame(fn) adds to the shell, whatever modules
// are served: fn({wb, target}) → {title, top, side, band, cls, color} or null, title before the page's title, top in the
// top bar, side in the sidebar's tools above the menu's filter (the assistant's entry), band between the top bar and the
// page, cls a class of the shell and color its --member colour.
//
// The menu groups the modules under small section headings (SECTIONS): Runtime (the overview), Configuration, Cluster,
// Feature config (the listeners — the engine's ports and their features, on one page — and the hosts first, then every
// protocol and feature module, the tunnel's and the LLM's roles under them, and last of all WebDav, BitTorrent and
// sync) and Administration. A module's pages and a port's features start collapsed; only a click on
// their head opens them, and which ones are open is kept in localStorage (OPEN_KEY), so a refresh keeps it. The menu's
// filter (Ctrl+K, ⌘K or /) keeps the entries that match, and Enter in it opens the first. The sidebar's foot links the
// deprecated design kept at legacy/.
//
// WB.page() is the page shown, as a panel sends it for context: {module, page, title, crumb, hash, selection, editable},
// where selection is what the page last gave WB.select(value) (a port, a route, a difference), cleared when the page
// changes, and editable what the page's editor declares (I154). A page that edits the config registers its editor
// with WB.editor({describe() → {members, formats, tab, unsaved, assistant_draft}, call(name, args) → Promise}),
// cleared when the page changes too; WB.pageTool(name, args) hands it the assistant's page tools' calls (page_get,
// page_edit, page_revert), which draft into the page and never submit or save it.
//
// workbench：先登录，左侧菜单的第一级即各模块（网关的通用页、账户页面、各协议与功能模块、隧道与 LLM 各角色），第二级为模块的
// 页面，右侧为所选页面。控制台提供某服务端模块时（GET /api/workbench 列出）才显示该模块：admin.console 提供配置本身的
// 模块与同进程运行的每个角色的模块，角色自己的控制台只提供该角色的。模块用 WB.module(def) 注册，字段见上。
// nav 也可为函数（菜单重建时再次调用，其标签为模块自己取好的文字）；条目可为指向其他模块页面的外链，或带 kids 的可折叠节点，
// 其子项为第三级链接；节点或子项可带 ask（“问 AI”的 spec，见 ai/ask.js，I128），其行上即有助手按钮。boot 在外框构建完成后调用一次。topbar 在每次构建外框时调用，返回的元素放在顶栏中（每个页面都有），
// shell 为外框根元素，供页面旁的面板（助手）使用。WB.page() 返回当前页面（面板作为上下文发送），WB.select(value) 记录页面的
// 选中项，切换页面时清除。编辑配置的页面用 WB.editor({describe, call}) 登记其编辑器（切换页面时清除），WB.page() 的 editable
// 即其声明；WB.pageTool(name, args) 把助手页面工具的调用（page_get、page_edit、page_revert）交给它：只在页面上起草，从不提交或保存。
// roles：可选，模块页面所需的角色（fit 的 app 角色，如 llm.hub、sync），只有二进制编译了其中之一（GET /api/workbench 的
// built 列出；服务端未给出列表时照常显示）才显示该模块，例如用 -without app/standard 构建的 fit 不显示 LLM、隧道或同步页面。
// managerOnly：管理端自己的模块（账户页面），从不针对成员绘制。badge()：可选，返回 {text, kind, title} 或 null，绘制在模块的
// 菜单行上，每次重建时再次调用（如集群菜单上正在触发的告警数，I147）。节点切换器（I143）：URL 带 ?node=<成员> 的页面针对管理端的该
// 成员绘制，模块的请求由管理端转发（UI.target()）；菜单为管理端可打开的成员模块（GET /api/n/<成员>/workbench），不含管理端
// 自己的模块；WB.frame(fn) 不论提供哪些模块都向外框添加内容：fn({wb, target}) → {title, top, side, band, cls, color} 或 null，side 放在
// 侧栏菜单筛选框之上（助手入口）。菜单以小标题分组（SECTIONS）：运行时（概览）、配置、集群、功能配置（监听——引擎的端口及其功能同在
// 一页——与 Host 在最前，其后是各协议与功能模块，隧道与 LLM 各角色挂在它们下面，末尾依次为 WebDav、BitTorrent、数据同步）与管理。模块页面与
// 端口功能默认收起，只有用户点击其头部才展开，展开状态存入 localStorage（OPEN_KEY），刷新后保持。筛选框（Ctrl+K、⌘K 或 /）保留匹配项，
// 按 Enter 打开第一项。under：模块属于的功能配置模块（如 tunnel.hub 属于 gw.tunnel），不再单独成为菜单项，其页面挂在该模块条目下。
// 侧栏底部链接到保留在 legacy/ 的旧版设计。
(function () {
  'use strict';
  var h = UI.h, t = UI.t;

  UI.addI18n({
    'en': {
      'wb.sub': 'Workbench', 'wb.version': 'fit version', 'wb.home': 'Home', 'wb.filter': 'Filter the menu', 'wb.fold': 'Collapse the menu', 'wb.none': 'Nothing here',
      'wb.empty': 'This console serves no module: nothing runs that has pages.',
      'wb.global': 'General config', 'wb.legacy': 'Legacy UI', 'wb.legacyT': 'Open the earlier (deprecated) design of these pages',
      'wb.noMatch': 'No menu item matches.', 'wb.jump': 'Enter opens the first match',
      'sec.gateway': 'Overview', 'sec.cluster': 'Cluster', 'sec.features': 'Feature config',
      'sec.admin': 'Administration',
      'tag.http': 'HTTP', 'tag.connect': 'HTTP CONNECT', 'tag.tcpudp': 'TCP/UDP', 'tag.tls': 'TLS',
      'tag.streaming': 'RTMP / RTSP / SRT', 'tag.mediaauth': 'media tokens', 'tag.webrtc': 'WebRTC',
      'tag.tunnel': 'Tunnel', 'tag.llm': 'LLM',
      'dp.title': 'Change the default password',
      'dp.note': 'You signed in as {user} with the default password fit run -admin set. It is temporary: change it now, before anything else. Until it is changed, the console does nothing else.',
      'dp.left': 'The default password stops working in {left}.',
      'dp.at': 'It stops working at {at}.',
      'dp.current': 'Current (default) password', 'dp.new': 'New password', 'dp.confirm': 'Confirm the new password',
      'dp.hint': 'At most 72 bytes (bcrypt\'s limit).',
      'dp.need': 'Enter the current password and the new one.',
      'dp.mismatch': 'The new passwords do not match.',
      'dp.same': 'The new password must differ from the current one.',
      'dp.submit': 'Change password and continue', 'dp.done': 'Password changed for {user}.',
      'dp.expired': 'The default password has expired and no longer works. Restart fit with -admin to get a new one, then sign in and change it in time.'
    },
    'zh-CN': {
      'wb.sub': '工作台', 'wb.version': 'fit 版本', 'wb.home': '主页', 'wb.filter': '筛选菜单', 'wb.fold': '收起菜单', 'wb.none': '没有匹配项',
      'wb.empty': '此控制台没有提供任何模块：没有带页面的功能在运行。',
      'wb.global': '通用配置', 'wb.legacy': '旧版界面', 'wb.legacyT': '打开这些页面之前的（已废弃）设计',
      'wb.noMatch': '没有匹配的菜单项。', 'wb.jump': '按 Enter 打开第一个匹配项',
      'sec.gateway': '概览', 'sec.cluster': '集群', 'sec.features': '功能配置',
      'sec.admin': '管理',
      'tag.http': 'HTTP', 'tag.connect': 'HTTP CONNECT', 'tag.tcpudp': 'TCP/UDP', 'tag.tls': 'TLS',
      'tag.streaming': 'RTMP / RTSP / SRT', 'tag.mediaauth': '媒体令牌', 'tag.webrtc': 'WebRTC',
      'tag.tunnel': '隧道', 'tag.llm': 'LLM',
      'dp.title': '修改默认密码',
      'dp.note': '你以 {user} 身份使用 fit run -admin 设置的默认密码登录。该密码是临时的：请先修改它。修改之前，控制台不能进行其他操作。',
      'dp.left': '默认密码将在 {left} 后失效。',
      'dp.at': '失效时间：{at}。',
      'dp.current': '当前（默认）密码', 'dp.new': '新密码', 'dp.confirm': '确认新密码',
      'dp.hint': '最多 72 字节（bcrypt 的限制）。',
      'dp.need': '请输入当前密码和新密码。',
      'dp.mismatch': '两次输入的新密码不一致。',
      'dp.same': '新密码必须与当前密码不同。',
      'dp.submit': '修改密码并继续', 'dp.done': '{user} 的密码已修改。',
      'dp.expired': '默认密码已过期，不能再使用。请以 -admin 重新启动 fit 获取新的默认密码，然后登录并及时修改。'
    }
  });

  // RANK is the menu's order inside its sections: the Runtime page and General config first, then the
  // feature config's pages — listeners and hosts first, the protocol and feature modules after them, ending with WebDav,
  // BitTorrent and sync — then the Cluster menu (a manager's) and the account pages. The modules it does not name sort
  // after those by group and order, so a role keeps its place without renumbering. A role's own pages are not menu
  // entries of their own: they hang under the feature config that runs them (under), and the JSON, Consistency, Config
  // history and Logs pages are linked from General config (hidden). / RANK 即菜单在各分组内的顺序：先“概览”分组的
  // 运行时与通用配置，再“功能配置”的各页面——监听与 Host 在最前，其后是各协议与功能模块，末尾依次为 WebDav、BitTorrent、
  // 数据同步——然后是集群菜单（管理端的）与账户页面。未列出的模块按组与 order 排在后面，角色因此无需改 order。角色自己的
  // 页面不单独成为菜单项：它们挂在运行它们的“功能配置”模块下（under）；JSON、一致性检查、配置历史与日志的页面由
  // “通用配置”链接它们（hidden）。
  var RANK = ['gw.overview', 'sys.config', 'gw.listeners', 'hosts',
    'gw.reverse', 'gw.forward', 'gw.l4', 'gw.tls', 'gw.cache', 'gw.streaming', 'gw.mediaauth', 'gw.medialib', 'gw.webrtc', 'gw.tunnel', 'gw.llm'];
  // TAGS are the small muted protocol or feature tags under a module's label. / 模块标签下方的小号协议或功能标记。
  var TAGS = { 'gw.reverse': 'tag.http', 'gw.forward': 'tag.connect', 'gw.l4': 'tag.tcpudp', 'gw.tls': 'tag.tls', 'gw.cache': 'tag.http',
    'gw.streaming': 'tag.streaming', 'gw.mediaauth': 'tag.mediaauth', 'gw.webrtc': 'tag.webrtc', 'gw.tunnel': 'tag.tunnel', 'gw.llm': 'tag.llm' };
  // LABELS are the names the menu words itself (sys.config's own word still names its pages). / 菜单自己取词的名称。
  var LABELS = { 'sys.config': 'wb.global' };
  // GROUP_TAGS are the words a role's name starts with, by its group. / 角色名称的前缀词（按组）。
  var GROUP_TAGS = { tunnel: 'tag.tunnel', llm: 'tag.llm' };
  // MANAGER_ONLY are the modules of the manager's own, beside those with managerOnly, never drawn against a member.
  // MANAGER_ONLY 为管理端自己的模块（另有带 managerOnly 的模块），从不针对成员绘制。
  var MANAGER_ONLY = ['account'];
  // SECTIONS group the menu under small headings, in this order: Overview (the Runtime page and General config), Cluster,
  // Feature config (the listeners and the hosts first, then every protocol and feature module, the tunnel's and the
  // LLM's roles under them, ending with WebDav, BitTorrent and sync) and Administration. A module none names is a feature
  // config module. / SECTIONS 以小标题对菜单分组（按此顺序）：概览（运行时页面与通用配置）、集群、功能配置（监听与 Host 在最前，
  // 其后是各协议与功能模块，隧道与 LLM 各角色挂在它们下面，末尾依次为 WebDav、BitTorrent、数据同步）与管理。未列出的模块
  // 归入“功能配置”。
  var SECTIONS = [
    ['sec.gateway', ['gw.overview', 'sys.config']],
    ['sec.cluster', ['cluster']],
    ['sec.features', null],
    ['sec.admin', ['ai', 'account']]
  ];
  // FEATURE_SECTION is the section no list names, whose list is null: Feature config, where a module sorts by group
  // and order. / FEATURE_SECTION 为没有列出模块的分组（其列表为 null）：功能配置，模块按组与 order 排序。
  var FEATURE_SECTION = (function () {
    for (var i = 0; i < SECTIONS.length; i++) if (!Array.isArray(SECTIONS[i][1])) return i;
    return 0;
  })();
  function sectionOf(m) {
    for (var i = 0; i < SECTIONS.length; i++) if (Array.isArray(SECTIONS[i][1]) && SECTIONS[i][1].indexOf(m.id) >= 0) return i;
    return FEATURE_SECTION;
  }
  var defs = [], frames = [];
  var OPEN_KEY = 'fit_wb_open', MINI_KEY = 'fit_wb_mini';

  function load(k) { try { return localStorage.getItem(k); } catch (e) { return null; } }
  function save(k, v) { try { localStorage.setItem(k, v); } catch (e) { /* ignore / 忽略 */ } }

  var refresh = function () { return Promise.resolve(); };
  // selection is what the page shown says is selected. / 当前页面声明的选中项。
  var selection = null;
  // editor is the editor the page shown registered, for the assistant's page tools. / 当前页面登记的编辑器，供助手的页面工具使用。
  var editor = null;

  // ---- The form the assistant may fill (page_fill) / 助手可以填写的表单（page_fill） ----
  // form is the form shown: the open dialog's when there is one, else the page's own when the page registered no
  // editor of the config (whose page_edit drafts it). Its fields get ids (data-ai-field) that page_fill names; a fill
  // types, ticks and picks as the person would (input and change events, so the page's own handlers run), marks what
  // it set, and never submits or clicks: the person's Save, and its review, do that. Secrets (password fields, fields
  // named so) are listed without their values and never filled.
  // form 是当前显示的表单：有打开的对话框时为对话框中的，否则（页面未登记配置编辑器时）为页面自身的。其字段获得 id
  // （data-ai-field），page_fill 按 id 指定；填写方式与用户相同（触发 input 与 change 事件，页面自己的处理照常运行），标出所填内容，
  // 从不提交或点击按钮：由用户点“保存”并经审核完成。机密字段（密码框、按名称判断）只列出不给值，也从不填写。
  // secretWords is fit's secretName (assistant/redact.go) on a label or a name: a password, a key, a token or a hash,
  // not a limit (max_, min_) or a file naming one. / 与 fit 的 secretName 相同的判断，作用于标签或名称。
  function secretWords(s) {
    var n = String(s || '').toLowerCase().trim().replace(/[\s-]+/g, '_');
    if (!n || /^(max|min)_/.test(n) || /_(file|env|ttl)$/.test(n)) return false;
    if (/password|secret|passphrase|密码|密钥|令牌/.test(n)) return true;
    return /^(passwd|pass|token|tokens|key|keys|apikey|api_key|hash|psk|private_key|credentials?)$/.test(n) || /_(token|tokens|key|keys|hash)$/.test(n);
  }
  var fills = null; // {scope, before: {id: {value, checked}}} / 本表单已填字段的原值
  function formScope() {
    var ms = document.querySelectorAll('.modal');
    if (ms.length) return { el: ms[ms.length - 1], kind: 'dialog', title: (ms[ms.length - 1].querySelector('.modal__head h3') || {}).textContent || '' };
    if (editor || !content) return null;
    return { el: content, kind: 'page', title: titleEl ? titleEl.textContent : '' };
  }
  function visible(el) { return !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length); }
  function fieldLabel(el) {
    var f = el.closest('label.field, .field'), l = f && f.querySelector('.field__label');
    var s = l ? l.textContent : '';
    if (!s && el.id) { var lf = document.querySelector('label[for="' + el.id + '"]'); if (lf) s = lf.textContent; }
    if (!s) { var lb = el.closest('label'); if (lb) s = lb.textContent; }
    s = s || el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.name || el.title || '';
    return s.replace(/\s+/g, ' ').trim().slice(0, 80);
  }
  function fieldEls(scope) {
    var n = 0;
    return Array.prototype.filter.call(scope.el.querySelectorAll('input, select, textarea'), function (el) {
      var ty = (el.type || '').toLowerCase();
      if (el.tagName === 'INPUT' && /^(hidden|file|submit|button|image|reset)$/.test(ty)) return false;
      if (el.closest('.ai-panel') || !visible(el)) return false;
      if (!el.getAttribute('data-ai-field')) { while (scope.el.querySelector('[data-ai-field="f' + (++n) + '"]')); el.setAttribute('data-ai-field', 'f' + n); }
      return true;
    }).slice(0, 120);
  }
  function typeOf(el) { return el.tagName === 'SELECT' ? 'select' : el.tagName === 'TEXTAREA' ? 'textarea' : (el.type || 'text').toLowerCase(); }
  function isSecret(el) { return typeOf(el) === 'password' || secretWords(fieldLabel(el)) || secretWords(el.name); }
  function fieldOf(el, full) {
    var ty = typeOf(el), d = { field: el.getAttribute('data-ai-field'), type: ty, label: fieldLabel(el) };
    if (isSecret(el)) d.secret = true;
    if (el.disabled || el.readOnly) d.disabled = true;
    if (ty === 'checkbox' || ty === 'radio') { d.checked = el.checked; if (ty === 'radio') d.value = el.value; }
    else if (!d.secret) { var v = String(el.value || ''); d.value = v.length > (full ? 4000 : 120) ? v.slice(0, full ? 4000 : 120) + '…' : v; }
    if (ty === 'select') d.options = Array.prototype.slice.call(el.options, 0, full ? 100 : 12).map(function (o) { return o.value === o.textContent ? o.value : o.value + ' (' + o.textContent.trim().slice(0, 40) + ')'; });
    return d;
  }
  function formFields(full) {
    var sc = formScope();
    return sc ? { scope: sc, fields: fieldEls(sc).map(function (el) { return fieldOf(el, full); }) } : null;
  }
  function fire(el) { ['input', 'change'].forEach(function (n) { el.dispatchEvent(new Event(n, { bubbles: true })); }); }
  function fillForm(args) {
    var f = formFields(false);
    if (!f || !f.fields.length) return Promise.reject(new Error('the page shows no form to fill now'));
    if (!fills || fills.scope !== f.scope.el) fills = { scope: f.scope.el, before: {} };
    var filled = [], skipped = [];
    (args.fields || []).forEach(function (x) {
      var el = f.scope.el.querySelector('[data-ai-field="' + String(x.field).replace(/"/g, '') + '"]'), v = x.value;
      if (!el) { skipped.push({ field: x.field, why: 'not on the page now' }); return; }
      if (el.disabled || el.readOnly) { skipped.push({ field: x.field, why: 'disabled' }); return; }
      if (isSecret(el)) { skipped.push({ field: x.field, why: 'a secret: the person types it' }); return; }
      var id = el.getAttribute('data-ai-field'), ty = typeOf(el);
      if (!(id in fills.before)) fills.before[id] = { value: el.value, checked: el.checked };
      if (ty === 'checkbox') el.checked = v === true || v === 'true' || v === 1 || v === 'on';
      else if (ty === 'radio') {
        var on = v === true || v === 'true' || String(v) === el.value;
        if (!on) { skipped.push({ field: x.field, why: 'set a radio by true or its value' }); return; }
        el.checked = true;
      } else if (ty === 'select') {
        var want = String(v).toLowerCase(), opt = Array.prototype.filter.call(el.options, function (o) { return o.value.toLowerCase() === want || o.textContent.trim().toLowerCase() === want; })[0];
        if (!opt) { skipped.push({ field: x.field, why: 'no such option' }); return; }
        el.value = opt.value;
      } else el.value = String(v);
      fire(el);
      el.classList.add('ai-filled');
      filled.push({ field: id, label: fieldLabel(el), value: ty === 'checkbox' ? el.checked : el.value });
    });
    if (filled.length) UI.toast(UI.t('ff.filled', { summary: args.summary || '' }));
    return Promise.resolve({ filled: filled, skipped: skipped, where: f.scope.kind,
      note: 'typed into the form and marked, not submitted: the person checks it, clicks Save, reviews the listed changes and confirms' });
  }
  function revertFills() {
    var sc = formScope();
    if (!fills || !sc || fills.scope !== sc.el) return Promise.reject(new Error('there is nothing of yours to take back on the form shown'));
    var n = 0;
    Object.keys(fills.before).forEach(function (id) {
      var el = sc.el.querySelector('[data-ai-field="' + id + '"]'), b = fills.before[id];
      if (!el) return;
      if (typeOf(el) === 'checkbox' || typeOf(el) === 'radio') el.checked = b.checked; else el.value = b.value;
      fire(el); el.classList.remove('ai-filled'); n++;
    });
    fills = null;
    return Promise.resolve({ reverted: true, fields: n });
  }
  window.WB = {
    // page returns the page shown, for a panel's context. / 返回当前页面，供面板作为上下文。
    page: function () {
      var editable, form = null;
      try { editable = editor && editor.describe ? editor.describe() || undefined : undefined; } catch (e) { editable = undefined; }
      try { form = formFields(false); } catch (e) { form = null; }
      if (form && form.fields.length) {
        editable = editable ? Object.assign({}, editable) : { members: [] };
        editable.fields = form.fields.slice(0, 60);
        editable.form = form.scope.kind;
        if (form.scope.title) editable.form_title = form.scope.title;
      }
      return {
        module: shownPage.module, page: shownPage.navId, title: titleEl ? titleEl.textContent : '',
        crumb: crumbEl ? crumbEl.textContent : '', hash: location.hash, selection: selection, editable: editable
      };
    },
    // select records what the page shown has selected. / 记录当前页面的选中项。
    select: function (v) { selection = v == null ? null : v; },
    // editor registers the page's editor, or none. / 登记页面的编辑器（null 表示没有）。
    editor: function (ed) { editor = ed || null; },
    // pageTool runs a page tool's call on the page's editor: a Promise of its result. / 在页面编辑器上执行页面工具的调用。
    // page_fill fills the form shown; page_get adds it to the editor's answer; page_revert takes the fills back first.
    // page_fill 填写当前表单；page_get 在编辑器的应答中附上表单；page_revert 先撤回所填内容。
    pageTool: function (name, args) {
      args = args || {};
      try {
        var sc = formScope();
        if (name === 'page_fill') return fillForm(args);
        if (name === 'page_revert' && fills && sc && fills.scope === sc.el) return revertFills();
        if (name === 'page_get') {
          var f = formFields(true), withForm = function (r) {
            if (f && f.fields.length) { r = r && typeof r === 'object' ? r : {}; r.form = { where: f.scope.kind, title: f.scope.title || undefined, fields: f.fields }; }
            return r;
          };
          if (editor && editor.call) return Promise.resolve(editor.call(name, args)).then(withForm);
          if (f && f.fields.length) return Promise.resolve(withForm({}));
        }
        if (!editor || !editor.call) return Promise.reject(new Error('the page shown edits no config: it holds no draft'));
        return Promise.resolve(editor.call(name, args));
      } catch (e) { return Promise.reject(e); }
    },
    // menu lists the modules shown, in the menu's order, each with the words the menu gives it and the section it is
    // under (a SECTIONS key), for pages that follow the menu, as the Overview's blocks do. / menu 按菜单顺序列出模块、
    // 菜单名称与其分组（SECTIONS 的键），供跟随菜单顺序的页面（如概览分块）使用。
    menu: function () {
      return mods.filter(function (m) { return !parentOf(m) && !m.def.hidden; })
        .map(function (m) { return { id: m.id, label: labelOf(m), section: SECTIONS[sectionOf(m)][0] }; });
    },
    // refresh reads the modules served again and rebuilds the menu when they changed, as after a config that starts
    // or stops a role. / 重新读取所提供的模块，变化时重建菜单（如启动或停止角色的配置之后）。
    refresh: function () { return refresh(); },
    // refreshMenu calls every dynamic module's nav again and rebuilds only the sidebar, keeping the page shown and
    // its open state and filter; the Engine menu follows a config change with it. / 重新调用各动态模块的 nav，只重建侧栏
    // （保留当前页面、展开状态与筛选）；引擎菜单据此跟随配置变化。
    refreshMenu: function () {
      if (!navEl) return;
      try {
        mods.forEach(function (m) { if (m.dyn) m.nav = navOf(m.def); });
        rebuildTree();
      } catch (e) { UI.fail(e); }
    },
    // frame adds fn to what every shell is built with (the node switcher's). / 为每次构建的外框添加内容（节点切换器的）。
    frame: function (fn) { if (typeof fn === 'function') frames.push(fn); },
    module: function (def) {
      def.server = def.server || def.id;
      def.order = def.order || 0;
      defs.push(def);
      if (def.i18n) UI.addI18n(def.i18n, def.id);
      if (def.words) {
        var en = {}, zh = {};
        def.words.forEach(function (w) { en[w[0]] = w[1]; zh[w[0]] = w[2]; });
        UI.addI18n({ 'en': en, 'zh-CN': zh }, def.id);
      }
    }
  };

  // The state of the page shown. / 当前页面的状态。
  var mods = [], byId = {}, open = {}, items = {}, nodes = {}, ports = {}, current = null;
  var shownPage = { module: '', navId: '' };
  // locked: the session must change its default password first, so no page is drawn. / 须先修改默认密码，不绘制任何页面。
  var locked = false;
  var root, titleEl, crumbEl, toolsEl, content, navEl, filterEl;

  try { open = JSON.parse(load(OPEN_KEY) || '{}') || {}; } catch (e) { open = {}; }

  // word(m, key) is a module's word. / 模块的词。
  function word(m, key) { return m.ui ? m.ui.t(key) : UI.t(key); }
  // labelOf is the menu's name for a module: its own word, or the menu's for the few it renames. A tunnel or LLM role
  // is named with its group first (Tunnel Hub, LLM Hub), since both groups have a hub, a node and a proxy.
  // labelOf 返回模块在菜单中的名称：通常是模块自己的词，少数由菜单改名。隧道与 LLM 的角色名前加上其组名（隧道 Hub、LLM Hub），
  // 因为两组都有 hub、节点与 proxy。
  function labelOf(m) {
    if (LABELS[m.id]) return t(LABELS[m.id]);
    var own = word(m, m.label), grp = GROUP_TAGS[m.group];
    if (!grp) return own;
    var pre = t(grp), cjk = /[\u3400-\u9fff]/;
    return pre + (cjk.test(pre.slice(-1)) && cjk.test(own.charAt(0)) ? '' : ' ') + own;
  }
  // rank is a module's place in the flat menu. / 模块在扁平菜单中的位置。
  function rank(m) {
    var i = RANK.indexOf(m.id);
    if (i >= 0) return i;
    return (m.group === 'tunnel' ? 100 : m.group === 'llm' ? 200 : 300) + (m.order || 0);
  }
  // navOf resolves a module's nav: an array, or a function that is called again on every rebuild.
  // navOf 解析模块的 nav：数组，或每次重建时再次调用的函数。
  function navOf(d) {
    try { return typeof d.nav === 'function' ? (d.nav() || []) : (d.nav || []); } catch (e) { return []; }
  }
  // navLabel is a nav item's text: a module's word, or, in a dynamic nav, the text the module wrote itself.
  // navLabel 返回导航条目的文字：静态 nav 取模块的词条，动态 nav 用模块自己写好的文字。
  function navLabel(m, s) { return m.dyn ? String(s == null ? '' : s) : word(m, s); }
  // tagOf is the small tag under a module's label: its own word, or the menu's.
  // tagOf 返回模块标签下方的小标记：模块自己的词，或菜单的词。
  function tagOf(m) { return m.tag ? word(m, m.tag) : TAGS[m.id] ? t(TAGS[m.id]) : null; }
  // text is a module's (or a port's) label row: the label, and the tag under it when it has one, so that the labels
  // of the modules whose tags are long still read in full. / 标签行：标签，若有小标记则小字置于其下，长标记不会截断标签。
  function text(m, label, tag) {
    return h('div.tree__text', h('span.ellipsis', label), tag ? h('span.tree__tag', tag) : null);
  }
  // badgeOf is the badge a module's badge() asks for on its menu row, or null. / 模块 badge() 要求在其菜单行上显示的徽标。
  function badgeOf(m) {
    var b = null;
    try { b = typeof m.def.badge === 'function' ? m.def.badge() : null; } catch (e) { b = null; }
    if (!b || b.text == null || b.text === '') return null;
    return h('span.tree__badge' + (b.kind ? '.tree__badge--' + b.kind : ''), { title: b.title || '', 'aria-label': b.title || '' }, String(b.text));
  }

  function setOpen(key, on, el) {
    open[key] = on;
    if (el) {
      el.classList.toggle('is-open', on);
      var head = el.querySelector(':scope > .tree__head');
      if (head) head.setAttribute('aria-expanded', on ? 'true' : 'false');
    }
    save(OPEN_KEY, JSON.stringify(open));
  }

  // tree builds the menu: modules, and the pages of each module with several of them under it. A module with one
  // page or one external link is a direct link; a nav item with kids is a collapsible node whose children are the
  // third level. A module with under is no entry of its own: it is drawn under its feature config module, below that
  // module's own pages; one with hidden has no entry at all, another module's pages linking its pages (General config's
  // JSON, Consistency, Config history and Logs). / 构建菜单：一级为模块，多页模块的页面在其下（缩进）；只有一页或一个外链的
  // 模块直接链接；带 kids 的条目为可折叠节点，其子项为第三级。带 under 的模块不单独成为条目：它绘制在所属“功能配置”模块
  // 的条目下，在其自身页面之后；带 hidden 的模块完全不成为条目，其页面由其他模块的页面链接（通用配置的 JSON、一致性检查、
  // 配置历史与日志）。
  function tree() {
    var out = [], sec = -1;
    mods.forEach(function (m) {
      if (parentOf(m) || m.def.hidden) return;
      var s2 = sectionOf(m);
      if (s2 !== sec) { sec = s2; out.push(h('div.nav__label', { 'data-sec': String(s2) }, t(SECTIONS[s2][0]))); }
      out.push(entry(m));
    });
    return out;
  }
  // underOf are the modules drawn under a feature config module, in the menu's order. / 挂在某功能配置模块下的模块，按菜单顺序。
  function underOf(id) {
    return mods.filter(function (m) { return m.def.under === id; }).sort(function (a, b) { return rank(a) - rank(b); });
  }
  // parentOf is the feature config module a module hangs under, or null when this console does not serve it: a role's
  // own console serves the role alone, so the role is then an entry of its own, with its pages, rather than a page of a
  // module that is not there. / parentOf 返回模块所属的功能配置模块；本控制台不提供该模块时返回 null：角色自己的控制台只
  // 提供该角色，此时角色本身成为菜单项（页面在其下），而不是挂在并不存在的模块下。
  function parentOf(m) {
    var p = m.def.under && byId[m.def.under];
    return p && !p.def.hidden ? p : null;
  }
  // entry is a module's menu entry. / 模块的菜单条目。
  function entry(m) {
      var label = labelOf(m), tag = tagOf(m), under = parentOf(m) ? underOf(m.id) : [];
      var one = m.nav.length === 1 && !under.length ? m.nav[0] : null;
      // A module of one external link is itself that link. It is not marked active: the page it opens belongs to
      // another module, whose own entry is what marks it. / 只有一个外链的模块本身即该外链；它不算作活动项：它打开的页面
      // 属于其他模块，由那个模块的条目标记。
      if (one && one.href && !one.kids) {
        return h('a.nav__item.tree__leaf.tree__mod', { href: one.href, title: navLabel(m, one.title || one.label) },
          UI.icon(m.icon || one.icon), text(m, label, tag), badgeOf(m));
      }
      // A module of one page is a page of its own. / 只有一页的模块直接链接到该页。
      if (one && one.id && !one.kids && !one.href) {
        var href = '#/' + m.id + '/' + one.id;
        var a = h('a.nav__item.tree__leaf.tree__mod', { href: href, 'data-href': href, title: label },
          UI.icon(m.icon || one.icon), text(m, label, tag), badgeOf(m));
        items[m.id + '/' + one.id] = a;
        return a;
      }
      var mkey = 'm:' + m.id, isOpen = open[mkey] === true;
      var kids = h('div.tree__kids');
      m.nav.forEach(function (p) { kids.appendChild(item(m, p)); });
      under.forEach(function (c) { kids.appendChild(underNode(c)); });
      var node = h('div.tree__node' + (isOpen ? '.is-open' : ''), { 'data-key': mkey },
        h('a.nav__item.tree__head', {
          href: '#/' + m.id, title: label, 'aria-expanded': isOpen ? 'true' : 'false',
          onclick: function (e) { e.preventDefault(); toggle(node, mkey); }
        }, UI.icon(m.icon), text(m, label, tag), badgeOf(m), h('span.tree__chev', UI.icon('chev'))), kids);
      nodes[m.id] = node;
      return node;
  }
  // underNode is a module under a feature config module (a tunnel or LLM role): a collapsible node whose children are
  // that module's pages, opened by a click like a module's or a port's. / underNode 是挂在功能配置模块下的模块（隧道或 LLM
  // 角色）：可折叠节点，其子项为该模块的页面，与模块或端口一样由点击展开。
  function underNode(c) {
    var key = 'm:' + c.id, isOpen = open[key] === true;
    var kids = h('div.tree__kids');
    c.nav.forEach(function (p) {
      var label = navLabel(c, p.label);
      if (p.kids) { kids.appendChild(portNode(c, p)); return; }
      var href = p.href || '#/' + c.id + '/' + p.id;
      kids.appendChild(h('a.nav__item.tree__leaf.tree__d3.tree__link', { href: href, 'data-href': href, title: label }, UI.icon(p.icon), h('span.ellipsis', label)));
    });
    var node = h('div.tree__node.tree__role' + (isOpen ? '.is-open' : ''), { 'data-key': key },
      h('a.nav__item.tree__head.tree__d2', {
        href: '#', title: labelOf(c), 'aria-expanded': isOpen ? 'true' : 'false',
        onclick: function (e) { e.preventDefault(); toggle(node, key); }
      }, UI.icon(c.icon), text(c, labelOf(c), tagOf(c)), h('span.tree__chev', UI.icon('chev'))), kids);
    nodes[c.id] = node;
    return node;
  }
  // item is a module's child in the menu: a page, an external link, a collapsible node (a port), or a muted row.
  // item 是模块在菜单中的子项：页面、外链、可折叠节点（端口）或无链接的灰色行。
  function item(m, n) {
    if (n.kids) return portNode(m, n);
    if (n.href) return extLink(m, n);
    if (n.id) return leaf(m, n);
    return h('span.nav__item.tree__leaf.tree__d3.tree__kid--muted', { title: navLabel(m, n.label) },
      n.icon ? UI.icon(n.icon) : null, h('span.ellipsis', navLabel(m, n.label)));
  }
  function toggle(node, key) { setOpen(key, !node.classList.contains('is-open'), node); }
  function leaf(m, n) {
    var label = navLabel(m, n.label), href = '#/' + m.id + '/' + n.id;
    var a = h('a.nav__item.tree__leaf.tree__d2', { href: href, 'data-href': href, title: label }, UI.icon(n.icon), h('span.ellipsis', label));
    items[m.id + '/' + n.id] = a;
    return a;
  }
  function extLink(m, n) {
    var label = navLabel(m, n.label);
    return h('a.nav__item.tree__leaf.tree__d2.tree__link', { href: n.href, title: navLabel(m, n.title || n.label), 'data-href': n.href },
      n.icon ? UI.icon(n.icon) : null, h('span.ellipsis', label));
  }
  // askOf is the Ask AI button of a menu item's ask (I128), or null without one or without the assistant.
  // askOf 返回菜单项 ask 的“问 AI”按钮（I128）；没有 ask 或没有助手时为 null。
  function askOf(spec) {
    var b = spec && window.FitAI && FitAI.askButton ? FitAI.askButton(spec, { label: false, cls: 'tree__ask' }) : null;
    return b || null;
  }
  // portNode is a collapsible node (one listener port): its head toggles it, its kids are the third level; a port is
  // collapsed until it is opened. / portNode 是可折叠节点（一个监听端口）：头部切换展开，子项为第三级；端口默认收起。
  function portNode(m, n) {
    var pkey = 'p:' + m.id + '/' + n.id, isOpen = open[pkey] === true;
    var kids = h('div.tree__kids');
    (n.kids || []).forEach(function (k) { kids.appendChild(kid(m, k)); });
    var node = h('div.tree__node.tree__port' + (isOpen ? '.is-open' : ''), { 'data-key': pkey },
      h('a.nav__item.tree__head.tree__d2.tree__port__head', {
        href: '#', title: navLabel(m, n.title || n.label), 'aria-expanded': isOpen ? 'true' : 'false',
        onclick: function (e) { e.preventDefault(); toggle(node, pkey); }
      }, UI.icon(n.icon || 'listen'), text(m, navLabel(m, n.label), navLabel(m, n.tag)), h('span.tree__chev', UI.icon('chev'))), kids);
    var ask = askOf(n.ask);
    if (ask) node.appendChild(ask);
    ports[pkey] = node;
    return node;
  }
  // kid is a port's feature: a link to the page that edits it, with its count, or a muted row without a page.
  // kid 是端口的一项功能：指向编辑其的页面的链接（带数量），或无页面的灰色行。
  function kid(m, k) {
    var label = navLabel(m, k.label), title = navLabel(m, k.title || k.label);
    var count = k.count != null && k.count !== '' ? h('span.tree__count', String(k.count)) : null;
    var ico = k.icon ? UI.icon(k.icon) : null;
    if (!k.href) return h('span.nav__item.tree__leaf.tree__d3.tree__kid--muted', { title: title }, ico, h('span.ellipsis', label), count);
    var a = h('a.nav__item.tree__leaf.tree__d3.tree__link', { href: k.href, title: title, 'data-href': k.href }, ico, h('span.ellipsis', label), count);
    // A kid with an Ask AI button is a row of the link and the button. / 带“问 AI”按钮的子项是链接与按钮组成的一行。
    var ask = askOf(k.ask);
    return ask ? h('div.tree__row', a, ask) : a;
  }

  // rebuildTree draws the sidebar again from the modules' nav, keeping the open state and the filter, and marks the
  // page shown. / 用各模块的 nav 重新绘制侧栏，保留展开状态与筛选，并标记当前页面。
  function rebuildTree() {
    if (!navEl) return;
    items = {}; nodes = {}; ports = {};
    UI.mount(navEl, tree());
    filter(filterEl ? filterEl.value : '');
    markActive();
  }

  // filter hides the menu items whose labels lack q; it is recursive, so a module or port stays visible when any of
  // its descendants matches, and every matching descendant is shown. A head match shows all its children, and a
  // node is open while filtering. / filter 隐藏标签不含 q 的菜单项；它递归进行：任一后代匹配时模块或端口仍显示，
  // 且显示所有匹配的后代；头部自身匹配时显示其全部子项；筛选时节点展开。
  function filter(q) {
    q = (q || '').trim().toLowerCase();
    var on = !!q;
    function matches(el) { return !on || el.textContent.toLowerCase().indexOf(q) >= 0; }
    function kidsOf(n) {
      var out = [];
      Array.prototype.forEach.call(n.children, function (c) { if (c.classList.contains('tree__kids')) out.push(c); });
      return out[0] || null;
    }
    function filterNode(n, force) {
      n.classList.toggle('is-filtered', on);
      var head = n.querySelector(':scope > .tree__head') || n;
      var headHit = force || !on || matches(head);
      var box = kidsOf(n), any = false;
      if (box) {
        Array.prototype.forEach.call(box.children, function (c) {
          var shown;
          if (c.classList.contains('tree__node')) shown = filterNode(c, headHit);
          else { shown = headHit || matches(c); c.hidden = on && !shown; }
          if (shown) any = true;
        });
      }
      var vis = !on || headHit || any;
      n.hidden = on && !vis;
      return vis;
    }
    var label = null, shown = false;
    function closeLabel() { if (label) label.hidden = on && !shown; }
    Array.prototype.forEach.call(navEl.children, function (c) {
      if (c.classList.contains('nav__label')) { closeLabel(); label = c; shown = false; return; }
      if (c.classList.contains('nav__none')) return;
      var vis = c.classList.contains('tree__node') ? filterNode(c, false) : !(c.hidden = on && !matches(c));
      if (vis) shown = true;
    });
    closeLabel();
    var none = navEl.querySelector(':scope > .nav__none');
    var any = !on || Array.prototype.some.call(navEl.querySelectorAll('.nav__item'), function (a) { return !a.closest('[hidden]'); });
    if (on && !any && !none) navEl.appendChild(h('div.nav__none.small.muted', t('wb.noMatch')));
    if ((!on || any) && none) none.remove();
  }
  // firstMatch is the first page link the filter leaves shown, which Enter in the filter opens. / 筛选后第一个可见的页面链接，
  // 在筛选框中按 Enter 打开它。
  function firstMatch() {
    var links = navEl.querySelectorAll('a.nav__item[href]');
    for (var i = 0; i < links.length; i++) {
      var a = links[i], href = a.getAttribute('href');
      if (a.closest('[hidden]') || a.classList.contains('tree__head') || !href || href === '#') continue;
      return a;
    }
    return null;
  }

  // markActive marks the menu item of the page shown, its module, and every link whose target is the page shown. A
  // page's own item is marked only when the hash is that item's href exactly: a port's config link, or a role's part,
  // is not the feature config page it lands on, so that one click marks one row. / markActive 标记当前页面所属的菜单项与
  // 模块，以及目标为当前页面的每个链接。页面自身的条目仅当哈希与它的 href 完全一致时才标记：端口配置链接、角色的某一部分链接
  // 并不是它落到的那张功能配置页，因此一次点击只标记一行。
  function markActive() {
    var key = shownPage.module ? shownPage.module + '/' + shownPage.navId : '';
    function atHash(a) {
      var href = a.getAttribute('data-href');
      if (!href) return false;
      try { return decodeURI(href) === decodeURI(location.hash); } catch (e) { return href === location.hash; }
    }
    Object.keys(items).forEach(function (k) {
      var a = items[k];
      a.classList.toggle('is-active', a.getAttribute('data-href') ? atHash(a) : k === key);
    });
    Object.keys(nodes).forEach(function (k) { nodes[k].classList.toggle('has-active', k === shownPage.module); });
    markLinks();
  }
  // markLinks highlights the kid (or external) link whose href is the hash shown. / 高亮 href 即当前哈希的子项（或外链）。
  function markLinks() {
    if (!navEl) return;
    var hash = location.hash, hit = {}, roles = {}, nodes2 = {};
    function hitNodes(a) {
      for (var n = a.parentElement; n && n !== navEl; n = n.parentElement) {
        if (n.classList && n.classList.contains('tree__node') && n.getAttribute('data-key')) nodes2[n.getAttribute('data-key')] = true;
      }
    }
    navEl.querySelectorAll('a[data-href]').forEach(function (a) {
      var on = a.getAttribute('data-href') === hash;
      a.classList.toggle('is-active', on);
      if (on) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
      var port = a.closest('.tree__port');
      if (on && port) hit[port.getAttribute('data-key')] = true;
      var role = a.closest('.tree__role');
      if (on && role) roles[role.getAttribute('data-key')] = true;
      if (on) hitNodes(a);
    });
    // A link to a hidden module's page (General config's JSON, Consistency and the like) marks the module whose menu
    // links it: the page's own module has no row to mark. / 指向 hidden 模块页面的链接标记链接它的模块：页面自己的模块
    // 没有可标记的行。
    navEl.querySelectorAll('.tree__node').forEach(function (n) {
      if (nodes2[n.getAttribute('data-key')]) n.classList.add('has-active');
    });
    Object.keys(ports).forEach(function (k) { ports[k].classList.toggle('has-active', !!hit[k]); });
    navEl.querySelectorAll('.tree__role').forEach(function (n) {
      var id = String(n.getAttribute('data-key')).replace(/^m:/, '');
      n.classList.toggle('has-active', !!roles[n.getAttribute('data-key')] || id === shownPage.module);
    });
  }

  // The shell a module's routes draw into. / 模块路由绘制所用的外框。
  function shellFor(m) {
    return {
      tools: toolsEl,
      page: function (navId, title, crumb) {
        // The page shown is what a menu rebuild marks again. Visiting a page never opens its module's node: only a
        // click on the node's head does. / 所显示的页面在菜单重建时再次被标记。进入页面从不展开其模块节点：只有点击节点头部才展开。
        shownPage = { module: m.id, navId: navId };
        markActive();
        // The breadcrumb is the module, then the page for a module that has several. / 面包屑为模块，多页模块再加页面。
        var where = [labelOf(m)];
        var nav = m.nav.filter(function (n) { return n.id === navId; })[0];
        if (m.nav.length > 1 && nav) where.push(navLabel(m, nav.label));
        titleEl.textContent = title || '';
        crumbEl.textContent = crumb || where.join(' / ');
        document.title = (UI.target() ? '[' + UI.target() + '] ' : '') + (title ? title + ' · ' : '') + 'fit';
        UI.clear(toolsEl);
        return UI.clear(content);
      }
    };
  }

  function setup(m) {
    // A module of links only (the Engine menu) has no routes of its own. / 只有链接的模块（引擎菜单）没有自己的路由。
    if (typeof m.setup !== 'function') {
      if (!m.ready) { m.routes = {}; m.fallback = ''; m.ready = Promise.resolve(); }
      return m.ready;
    }
    if (!m.ready) {
      m.ready = Promise.resolve().then(function () { return m.setup(m.ui, shellFor(m)); }).then(function (r) {
        m.routes = (r && r.routes) || {};
        m.fallback = (r && r.fallback) || (m.nav[0] && m.nav[0].id) || '';
      });
      m.ready.catch(function () { m.ready = null; });
    }
    return m.ready;
  }

  // firstHash is the first target a module's menu offers: a page of its own, or a link. / 模块菜单的第一目标：自己的页面或链接。
  function firstHash(m) {
    var out = m.fallback ? '#/' + m.id + '/' + m.fallback : '';
    function walk(list) {
      for (var i = 0; i < list.length && !out; i++) {
        var n = list[i];
        if (n.id && !n.kids) out = '#/' + m.id + '/' + n.id;
        else if (n.href && n.href.indexOf('#/') === 0) out = n.href;
        else if (n.kids) walk(n.kids);
      }
    }
    walk(m.nav || []);
    return out;
  }
  // firstPage is the first page of any module that has one, for a URL that names none. / 任何有页面的模块的第一页。
  function firstPage() {
    for (var i = 0; i < mods.length; i++) {
      var m = mods[i];
      if (typeof m.setup !== 'function' || m.def.hidden) continue;
      for (var j = 0; j < m.nav.length; j++) if (m.nav[j].id && !m.nav[j].kids) return '#/' + m.id + '/' + m.nav[j].id;
    }
    return '';
  }

  function match(routes, path) {
    var parts = path.split('/').filter(Boolean);
    var keys = Object.keys(routes);
    for (var i = 0; i < keys.length; i++) {
      var pat = keys[i].split('/').filter(Boolean), params = {}, ok = pat.length === parts.length;
      for (var j = 0; ok && j < pat.length; j++) {
        if (pat[j][0] === ':') params[pat[j].slice(1)] = decodeURIComponent(parts[j]);
        else if (pat[j] !== parts[j]) ok = false;
      }
      if (ok) return function () { return routes[keys[i]](params); };
    }
    return null;
  }

  // route shows the page the URL names: #/<module>/<route>. / 显示 URL 所指的页面。
  function route() {
    if (locked) return;
    UI.stopTimers();
    UI.closeModals();
    selection = null;
    editor = null;
    fills = null;
    root.classList.remove('nav-open');
    markLinks();
    var path = location.hash.replace(/^#\/?/, '').split('?')[0];
    var slash = path.indexOf('/');
    var id = slash < 0 ? path : path.slice(0, slash), rest = slash < 0 ? '' : path.slice(slash + 1);
    var m = byId[id];
    if (!m) {
      var first = mods.length ? firstHash(mods[0]) : '';
      if (first && first !== location.hash) location.replace(first);
      return;
    }
    var seq = current = {};
    setup(m).then(function () {
      if (seq !== current) return;
      var run = match(m.routes, rest);
      // The URL names no page of the module: go to the first target it has, or to any page. / URL 未指定页面时转到其第一目标。
      if (!run) {
        var to = firstHash(m) || firstPage();
        if (to && to !== location.hash) location.replace(to);
        return;
      }
      run();
    }).catch(UI.fail);
  }

  // Ctrl+K or ⌘K (or / outside a field) goes to the menu's filter, from any page. / 在任何页面按 Ctrl+K、⌘K（或在输入框外按 /）
  // 跳到菜单筛选框。
  document.addEventListener('keydown', function (e) {
    if (!filterEl || !document.body.contains(filterEl)) return;
    var inField = /^(INPUT|TEXTAREA|SELECT)$/.test((e.target && e.target.tagName) || '') || (e.target && e.target.isContentEditable);
    if (((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && (e.key === 'k' || e.key === 'K')) || (e.key === '/' && !inField && !e.metaKey && !e.ctrlKey)) {
      e.preventDefault();
      if (root) { root.classList.remove('is-mini'); if (window.innerWidth <= 900) root.classList.add('nav-open'); }
      filterEl.focus(); filterEl.select();
    }
  });

  function build(wb, logout) {
    var served = {};
    (wb.modules || []).forEach(function (id) { served[id] = true; });
    var member = !!UI.target();
    // A module whose roles this build lacks is not shown. / 本构建缺少其所需角色的模块不显示。
    var built = Array.isArray(wb.built) ? wb.built : null;
    function isBuilt(d) { return !built || !d.roles || d.roles.some(function (r) { return built.indexOf(r) >= 0; }); }
    mods = defs.filter(function (d) { return served[d.server] && isBuilt(d) && !(member && (d.managerOnly || MANAGER_ONLY.indexOf(d.id) >= 0)); }).map(function (d) {
      var m = Object.create(d);
      m.ui = UI.scope(d.server, d.id);
      m.def = d;
      // A nav function is called now and again on every rebuild. / 函数形式的 nav 现在调用，并在每次重建时再次调用。
      m.dyn = typeof d.nav === 'function';
      m.nav = navOf(d);
      return m;
    });
    mods.sort(function (a, b) { return sectionOf(a) - sectionOf(b) || rank(a) - rank(b); });
    byId = {}; items = {}; nodes = {}; ports = {};
    shownPage = { module: '', navId: '' };
    mods.forEach(function (m) { byId[m.id] = m; });

    titleEl = h('div.topbar__title'); crumbEl = h('div.topbar__crumb'); toolsEl = h('div.row'); content = h('main.content');
    filterEl = h('input.input.input--sm.tree__filter', { type: 'search', placeholder: t('wb.filter'), 'aria-label': t('wb.filter'), title: t('wb.jump'),
      oninput: function () { filter(filterEl.value); },
      onkeydown: function (e) {
        if (e.key === 'Escape') { filterEl.value = ''; filter(''); filterEl.blur(); }
        else if (e.key === 'Enter') { var a = firstMatch(); if (a) { e.preventDefault(); a.click(); if (a.getAttribute('href').charAt(0) === '#') location.hash = a.getAttribute('href'); filterEl.blur(); } }
      } });
    navEl = h('nav.nav.tree', tree());
    var fold = h('button.btn.btn--ghost.btn--icon.btn--sm.wb-fold', { type: 'button', title: t('wb.fold'), 'aria-label': t('wb.fold'), onclick: function () {
      root.classList.toggle('is-mini'); save(MINI_KEY, root.classList.contains('is-mini') ? '1' : '0');
    } }, UI.icon('fold'));
    var user = wb.user || '';
    var foot = h('div.sidebar__foot',
      h('div.sidebar__user', { title: user }, h('span.sidebar__avatar', user.charAt(0) || '?'), h('span.ellipsis', user)),
      h('a.btn.btn--ghost.btn--sm.wb-legacy', { href: 'legacy/' + location.search + location.hash, title: t('wb.legacyT') }, t('wb.legacy')),
      h('button.btn.btn--ghost.btn--icon.btn--sm', { type: 'button', title: t('logout'), 'aria-label': t('logout'), onclick: function () { logout(); } }, UI.icon('logout')));
    // What the frames add: before the title, in the top bar, in the sidebar's tools and a band above the page. / 外框附加内容。
    var fr = [];
    frames.forEach(function (fn) { try { var x = fn({ wb: wb, target: UI.target() }); if (x) fr.push(x); } catch (e) { UI.fail(e); } });
    var search = h('div.tree__search', UI.icon('search'), filterEl, h('kbd', /Mac|iPhone|iPad/.test(navigator.platform || '') ? '⌘K' : 'Ctrl K'));
    var side = h('aside.sidebar', h('div.brand',
      // The logo and the name go to the home page, the one an empty URL opens. / 标志与名称回到主页（空 URL 打开的页面）。
      h('a.brand__home', { href: '#/', title: t('wb.home'), 'aria-label': t('wb.home') },
        h('div.brand__logo', UI.icon('logo')), h('div.brand__text', h('div.brand__name', 'fit'), h('div.brand__sub', t('wb.sub')))), fold),
      h('div.sidebar__tools', fr.map(function (x) { return x.side || null; }), search), navEl, foot);
    var menu = h('button.btn.btn--ghost.btn--icon.menu-btn', { type: 'button', 'aria-label': t('menu'), onclick: function () { root.classList.toggle('nav-open'); } }, UI.icon('menu'));
    // extra holds the top bar's tools, the assistant's Ask AI button among them. / extra 是顶栏工具，含助手的“问 AI”按钮。
    var extra = h('div.row.topbar__extra');
    // The running fit's version, read from the admin module's /status, in the top bar of every page. The console's
    // own root serves no /api/status: the module's is /api/m/admin/status (or, for a member, the manager's
    // /api/n/<member>/m/admin/status). A console without the admin module shows no version. / 顶栏显示正在运行的 fit
    // 版本，数据来自 admin 模块的 /status；控制台根路径没有 /api/status，模块的是 /api/m/admin/status（成员则经管理端
    // /api/n/<成员>/m/admin/status）。没有 admin 模块的控制台不显示版本。
    if ((wb.modules || []).indexOf('admin') >= 0) {
      var versionEl = h('span', { title: t('wb.version') });
      extra.appendChild(versionEl);
      UI.scope('admin').api('GET', '/api/status').then(function (st) {
        if (st && st.fit_version) UI.mount(versionEl, UI.badge('fit ' + st.fit_version));
      }).catch(function () {});
    }
    var top = h('header.topbar', menu, fr.map(function (x) { return x.title || null; }), h('div.topbar__head', titleEl, crumbEl), h('div.topbar__spacer'), toolsEl,
      fr.map(function (x) { return x.top || null; }), extra, h('div.topbar__sep'), UI.prefs());
    root = h('div.shell' + (load(MINI_KEY) === '1' ? '.is-mini' : ''), side, h('div.main', top, fr.map(function (x) { return x.band || null; }), content));
    fr.forEach(function (x) {
      if (x.cls) x.cls.split(' ').forEach(function (c) { if (c) root.classList.add(c); });
      if (x.color) root.style.setProperty('--member', x.color);
    });
    // The modules' own tools in the top bar, on every page. / 模块自己放在顶栏的工具，每个页面都有。
    mods.forEach(function (m) {
      if (typeof m.def.topbar !== 'function') return;
      try { var x = m.def.topbar(m.ui, root); if (x) extra.appendChild(x); } catch (e) { UI.fail(e); }
    });
    // The manager's assistant while a member's pages are shown: the member may serve none, and the entry, the panel and
    // the pages' Ask AI buttons are the manager's, working on the manager (its cluster tools take the member). A member
    // serving its own assistant keeps it. / 显示成员页面时用管理端自己的助手：成员可能没有助手，入口、面板与各页的“问 AI”
    // 按钮都来自管理端、作用于管理端（其集群工具按成员运行）。成员自己提供助手时用它自己的。
    if (member && !served['ai'] && wb.manager && (wb.manager.modules || []).indexOf('ai') >= 0) {
      var masst = (wb.manager && wb.manager.assistant) || null;
      if (masst && masst.enabled && masst.level !== 'off') mountManagerAssistant(root, side, extra, masst);
    }
    if (!mods.length) UI.mount(content, UI.empty(wb.member && wb.member.error ? wb.member.error : t('wb.empty')));
    return root;
  }

  // mountManagerAssistant mounts the manager's assistant in a member's shell: its panel beside the pages, its Ask AI
  // button in the top bar and its entry above the menu, all from the manager's root (/api/...), since the member serves
  // none. It is the ai module's own topbar that makes them, given a UI scoped to the console root rather than the member.
  // mountManagerAssistant 在成员的界面中挂载管理端的助手：页面旁的面板、顶栏的“问 AI”按钮与菜单上方的入口，都走管理端的根
  // 路径（/api/...），因为成员没有提供助手。它们由 ai 模块自己的 topbar 创建，使用指向控制台根而非成员的 UI。
  function mountManagerAssistant(root, side, extra, assistant) {
    var d = null;
    defs.forEach(function (x) { if (x.id === 'ai' && typeof x.topbar === 'function') d = x; });
    if (!d) return;
    try {
      if (window.FitAI) FitAI.state = assistant;
      var aiUI = UI.own('ai', 'ai');
      var ask = d.topbar(aiUI, root);
      if (ask) extra.appendChild(ask);
      var tools = side.querySelector('.sidebar__tools');
      if (tools) {
        var mac = /Mac|iPhone|iPad/.test(navigator.platform || ''), key = mac ? '⌘J' : 'Ctrl J';
        var entry = h('button.ai-side', { type: 'button', title: aiUI.t('p.shortcut', { key: key }), onclick: function () {
          if (window.FitAI && FitAI.toggle) FitAI.toggle();
        } }, h('span.ai-side__icon', UI.icon('sparkle')), h('span.ai-side__label', aiUI.t('p.launch')), h('kbd', key));
        tools.insertBefore(entry, tools.querySelector('.tree__search') || tools.firstChild);
      }
    } catch (e) { UI.fail(e); }
  }

  // boot calls each module's boot once after the shell is built; its async work may end with WB.refreshMenu.
  // boot 在外框构建完成后为每个模块调用一次 boot；其异步工作可在结束时调用 WB.refreshMenu。
  function boot() {
    mods.forEach(function (m) {
      var d = m.def;
      if (!d || typeof d.boot !== 'function' || d.booted) return;
      d.booted = true;
      Promise.resolve().then(function () { return d.boot(m.ui); }).catch(UI.fail);
    });
  }

  // fmtLeft is a countdown's text: 9:05, or 1:02:03. / 倒计时文字：9:05 或 1:02:03。
  function fmtLeft(ms) {
    var s = Math.max(0, Math.ceil(ms / 1000)), hh = Math.floor(s / 3600), mm = Math.floor(s % 3600 / 60), ss = s % 60;
    function p(n) { return (n < 10 ? '0' : '') + n; }
    return (hh ? hh + ':' + p(mm) : mm) + ':' + p(ss);
  }

  // changePage is the full page a session on the default password of `fit run -admin` gets instead of the workbench:
  // the current and a new password, and the time left before the default password stops working. It looks like the
  // login page. o: {session, onDone(), onLogout()}; it returns a function that stops its countdown.
  // changePage 是使用 `fit run -admin` 默认密码的会话看到的整页（代替工作台）：当前密码与新密码，以及默认密码失效前的
  // 剩余时间，外观同登录页。o：{session, onDone(), onLogout()}；返回停止其倒计时的函数。
  function changePage(el, o) {
    var s = o.session || {}, user = s.user || '';
    var until = s.password_expires ? Date.parse(s.password_expires) : NaN;
    var name = h('input', { type: 'text', name: 'username', autocomplete: 'username', value: user, hidden: true, readonly: true });
    var cur = h('input.input', { type: 'password', name: 'current-password', autocomplete: 'current-password' });
    var np = h('input.input', { type: 'password', name: 'new-password', autocomplete: 'new-password' });
    var cf = h('input.input', { type: 'password', name: 'confirm-password', autocomplete: 'new-password' });
    var err = h('div.callout.callout--danger', { hidden: true });
    var left = h('div.callout.callout--warn', { hidden: isNaN(until) });
    var b = h('button.btn.btn--primary', { type: 'submit', style: { width: '100%', height: '40px' } }, t('dp.submit'));
    var out = h('button.btn', { type: 'button', style: { width: '100%' }, onclick: function () { stop(); o.onLogout(); } }, UI.icon('logout'), t('logout'));
    function showErr(e) { err.textContent = e && e.message ? e.message : String(e); err.hidden = false; }
    var form = h('form.form', {
      onsubmit: function (e) {
        e.preventDefault(); err.hidden = true;
        if (!cur.value || !np.value) { showErr(t('dp.need')); return; }
        if (np.value !== cf.value) { showErr(t('dp.mismatch')); return; }
        if (np.value === cur.value) { showErr(t('dp.same')); return; }
        UI.busy(b, UI.api('POST', '/api/m/admin/account/password', { current_password: cur.value, password: np.value })).then(function (r) {
          stop();
          UI.toast(t('dp.done', { user: (r && r.user) || user }));
          o.onDone();
        }, showErr);
      }
    }, name, h('div.callout', UI.icon('info'), ' ', t('dp.note', { user: user })), left,
      UI.field(t('dp.current'), cur), UI.field(t('dp.new'), np, t('dp.hint')), UI.field(t('dp.confirm'), cf), err, b, out);
    var body = h('div.card__body', { style: { padding: '26px' } }, form);
    // expired replaces the form: the default password no longer works, only a restart with -admin helps.
    // expired 替换表单：默认密码已失效，只能以 -admin 重新启动。
    function expired() {
      stop();
      UI.mount(body, h('div.form', h('div.callout.callout--danger', UI.icon('alert'), ' ', t('dp.expired')),
        h('button.btn.btn--primary', { type: 'button', style: { width: '100%', height: '40px' }, onclick: o.onLogout }, UI.icon('logout'), t('logout'))));
    }
    var timer = null;
    function tick() {
      if (isNaN(until)) return;
      var ms = until - Date.now();
      if (ms <= 0) { expired(); return; }
      UI.mount(left, UI.icon('alert'), ' ', t('dp.left', { left: fmtLeft(ms) }), ' ',
        h('span.small.muted', t('dp.at', { at: UI.fmtTime(until / 1000) })));
    }
    function stop() { if (timer) clearInterval(timer); timer = null; }
    UI.mount(el, h('div.login', h('div.login__prefs', UI.prefs()), h('div.login__box',
      h('div.login__brand', h('div.brand__logo', UI.icon('logo')), h('div', h('div.brand__name', 'fit'), h('div.brand__sub.muted', t('dp.title')))),
      h('div.card', body))));
    tick();
    if (!isNaN(until) && until > Date.now()) timer = setInterval(tick, 1000);
    setTimeout(function () { if (document.body.contains(cur)) cur.focus(); }, 30);
    return stop;
  }

  document.addEventListener('DOMContentLoaded', function () {
    var app = document.getElementById('app');
    var started = false;
    // stopChange stops the change page's countdown; checking: a session read after a 403 is under way.
    // stopChange 停止修改页的倒计时；checking：403 之后的会话读取正在进行。
    var stopChange = null, checking = false;
    function unlock() { if (stopChange) stopChange(); stopChange = null; locked = false; }
    function showLogin() {
      unlock();
      UI.stopTimers();
      UI.closeModals();
      UI.loginPage(app, { brand: 'fit', sub: t('wb.sub'), username: 'admin', onSubmit: function (u, p) { return UI.login(u, p).then(enter); } });
    }
    function logout() { unlock(); UI.logout().then(showLogin, showLogin); }
    // enter goes on with a session: to the change page while its default password must be changed, else to the
    // workbench. / enter 以会话继续：须修改默认密码时进入修改页，否则进入工作台。
    function enter(s) {
      if (s && s.must_change_password) { showChange(s); return; }
      unlock();
      return run();
    }
    function showChange(s) {
      unlock();
      locked = true;
      UI.stopTimers();
      UI.closeModals();
      stopChange = changePage(app, {
        session: s, onLogout: logout,
        // The same session goes on: read it again, for its CSRF token and its state. / 同一会话继续：重新读取其 CSRF 令牌与状态。
        onDone: function () { UI.session().then(enter).catch(function (e) { if (e && e.status === 401) showLogin(); else UI.fail(e); }); }
      });
    }
    // A reply anywhere that asks for the default password's change sends the user to the change page.
    // 任何要求修改默认密码的应答都把用户带到修改页。
    UI.setMustChange(function () {
      if (locked || checking) return;
      checking = true;
      UI.session().then(function (s) {
        checking = false;
        if (s && s.must_change_password) showChange(s);
      }, function (e) { checking = false; if (e && e.status === 401) showLogin(); });
    });
    var served = '', assistantState = '';
    // stateOf is what the workbench draws by the assistant's state: its sidebar entry and the pages' Ask AI buttons; the
    // assistant's module is served while off too, for its Settings page. A member's pages also draw the manager's
    // assistant, so the manager's modules and assistant state count too. / stateOf 为助手状态的可比表示：侧栏入口与各页面的
    // “问 AI”按钮据此绘制；助手关闭时其模块仍提供，供设置页使用。成员的页面还绘制管理端的助手，因此管理端的模块与助手状态也计入。
    function stateOf(wb) { return JSON.stringify((wb && wb.assistant) || null); }
    // managerWork is the manager's own workbench while a member's pages are shown, for the manager's assistant; null on
    // the manager's own pages, and when it cannot be read (the member's pages are drawn without it). / managerWork 为显示
    // 成员页面时管理端自己的 workbench，供管理端的助手使用；管理端自己的页面、或无法读取时为 null（成员的页面不带它绘制）。
    function managerWork() {
      if (!UI.target()) return Promise.resolve(null);
      return UI.api('GET', '/api/workbench').catch(function () { return null; });
    }
    function withManager(wb, mgr) { if (mgr) wb.manager = mgr; return wb; }
    function managerState(wb) {
      var m = wb && wb.manager;
      return m ? (m.modules || []).join(',') + '|' + JSON.stringify(m.assistant || null) : '';
    }
    function run() {
      // A member that cannot be read is drawn with its error and the way back. / 无法读取的成员：显示其错误与返回方式。
      return Promise.all([UI.workbench().catch(function (e) {
        if (!UI.target() || (e && e.status === 401)) throw e;
        return { user: '', modules: [], member: { name: UI.target(), error: (e && e.message) || String(e) } };
      }), managerWork()]).then(function (r) {
        var wb = withManager(r[0], r[1]);
        served = (wb.modules || []).join(',');
        assistantState = stateOf(wb) + '|' + managerState(wb);
        UI.mount(app, build(wb, logout));
        if (!started) { window.addEventListener('hashchange', route); started = true; }
        boot();
        route();
      });
    }
    refresh = function () {
      if (locked) return Promise.resolve();
      return Promise.all([UI.workbench(), managerWork()]).then(function (r) {
        var wb = withManager(r[0], r[1]), now = stateOf(wb) + '|' + managerState(wb);
        if (locked || ((wb.modules || []).join(',') === served && now === assistantState)) return;
        var keep = mods.filter(function (m) { return m.ready; });
        served = (wb.modules || []).join(',');
        assistantState = now;
        UI.mount(app, build(wb, logout));
        // A module set up before keeps its setup; the page shown is drawn again. / 已初始化的模块保留其初始化结果；当前页面重新绘制。
        keep.forEach(function (k) { if (byId[k.id]) byId[k.id] = k; });
        mods = mods.map(function (m) { return byId[m.id]; });
        boot();
        route();
      });
    };
    UI.setUnauthorized(showLogin);
    UI.session().then(enter).catch(function (e) { if (e && e.status === 401) showLogin(); else UI.fail(e); });
  });
})();
