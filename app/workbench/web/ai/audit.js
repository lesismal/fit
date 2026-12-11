// The assistant's audit log (GET /api/audit): what it did for each user, the latest first: an answer's tool calls, a
// proposal applied (with the config version it made), refused, stale or discarded, a write the assistant made or the
// person confirmed, cancelled or left to expire, an Admin API request admin_exec made or cancelled (its method, path,
// member and status), a media library's files changed on the workbench's pages (I139), with the conversation, the skill
// and how it ended. Picked by user, kind and conversation, a page at a time; kept in the store within
// limits.max_audit_entries.
//
// 助手的审计日志（GET /api/audit）：助手为每个用户做过的事，最新的在前：一次回答的工具调用，提案的应用（及生成的配置版本）、
// 拒绝、过期或丢弃，助手做出或经用户确认、取消或过期的写入，admin_exec 做出或取消的管理 API 请求（其方法、路径、成员与状态码），
// 工作台页面上对媒体库文件的修改（I139），连同对话、技能与结果。可按用户、类型与对话筛选，分页读取；在
// limits.max_audit_entries 的限度内保存在 store 中。
(function () {
  'use strict';

  var WORDS = [
    ['n.audit', 'Audit log', '审计日志'],
    ['au.note', 'What the assistant did for each user: the tools an answer called, each proposal applied, refused, offered again or discarded; each write made, confirmed, cancelled or expired; each Admin API request made, or confirmed, cancelled or failed, with its method, path, member and status; and the media library files each user changed on the workbench\'s pages. Arguments are redacted and cut.',
      '助手为每个用户做过的事：每次回答调用的工具，以及每个提案的应用、拒绝、重新提供或丢弃；每次写入的完成、确认、取消或过期；每次管理 API 请求的完成、确认、取消或失败及其方法、路径、成员与状态码；以及每个用户在工作台页面上修改的媒体库文件。参数已脱敏并截断。'],
    ['au.kept', 'Kept in the store, the latest {max} entries.', '保存在 store 中，最多 {max} 条。'],
    ['au.notKept', 'Without admin.store, the log lasts until fit restarts; the latest {max} entries.', '未配置 admin.store：日志只保留到 fit 重启，最多 {max} 条。'],
    ['au.time', 'Time', '时间'], ['au.user', 'User', '用户'], ['au.kind', 'Kind', '类型'], ['au.conv', 'Conversation', '对话'],
    ['au.calls', 'Tool calls', '工具调用'], ['au.proposal', 'Proposal', '提案'], ['au.write', 'Write', '写入'],
    ['au.exec', 'Admin API', '管理 API'], ['au.member', 'member: {member}', '成员：{member}'], ['au.status', 'status', '状态码'],
    ['au.members', 'members: {members}', '成员：{members}'], ['au.outcome', 'Outcome', '结果'], ['au.version', 'Version', '版本'],
    ['au.all', 'All', '全部'], ['au.more', 'Older entries', '更早的记录'], ['au.none', 'No entries.', '没有记录。'],
    ['au.for', 'for {user}', '代 {user}'], ['au.moreCalls', 'and {n} more', '另有 {n} 个'], ['au.skill', 'skill {skill}', '技能 {skill}'],
    ['au.convFilter', 'Conversation ID', '对话 ID'],
    ['k.chat', 'answer', '回答'], ['k.apply', 'apply', '应用'], ['k.discard', 'discard', '丢弃'], ['k.tool', 'MCP call', 'MCP 调用'],
    ['k.media', 'media files', '媒体文件'], ['k.write', 'write', '写入'], ['k.exec', 'exec', '执行'], ['au.workbench', 'on the workbench\'s pages', '在工作台页面上'],
    ['au.mcp', 'over MCP, token {token}', '经 MCP，令牌 {token}'], ['o.ok', 'ok', '成功'],
    ['o.answer', 'answered', '已回答'], ['o.ask', 'asked', '已提问'], ['o.stopped', 'stopped', '已停止'], ['o.error', 'error', '出错'],
    ['o.max_tool_calls', 'tool call limit', '达到工具调用上限'], ['o.max_tokens_per_day', 'day\'s tokens spent', '当日 token 用尽'],
    ['o.confirm', 'awaited confirmation', '等待确认'],
    ['o.applied', 'applied', '已应用'], ['o.partial', 'applied, a purge failed', '已应用，清除失败'], ['o.failed', 'failed', '失败'],
    ['o.stale', 'offered again', '已重新提供'], ['o.refused', 'refused', '已拒绝'], ['o.discarded', 'discarded', '已丢弃'],
    ['o.cancelled', 'cancelled, nothing changed', '已取消，未做改动'], ['o.expired', 'not saved, the config changed', '未保存，配置已变化'],
    ['au.ask', 'Explain this failure and what to do about it.', '解释这次失败以及应如何处理。']
  ];
  var en = {}, zh = {};
  WORDS.forEach(function (w) { en[w[0]] = w[1]; zh[w[0]] = w[2]; });
  UI.addI18n({ 'en': en, 'zh-CN': zh }, 'ai');

  var KIND = { ok: 'ok', applied: 'ok', answer: 'ok', partial: 'warn', stale: 'warn', expired: 'warn', ask: '', stopped: '', discarded: '',
    cancelled: '', failed: 'danger', refused: 'danger', error: 'danger' };

  function word(UI, k) { var w = UI.t(k); return w === k ? k.replace(/^\w+\./, '') : w; }

  // auditPage draws the log into the shell sh. / 在外框 sh 中绘制日志。
  function auditPage(UI, sh) {
    var h = UI.h, t = UI.t;
    var el = sh.page('audit', t('n.audit'));
    var f = { user: '', kind: '', conversation: '' }, rows = [], last = 0;
    var userSel = h('select.select.select--sm', { onchange: function () { f.user = userSel.value; load(true); } });
    var kindSel = h('select.select.select--sm', { onchange: function () { f.kind = kindSel.value; load(true); } },
      [['', t('au.all')], ['chat', t('k.chat')], ['apply', t('k.apply')], ['discard', t('k.discard')], ['write', t('k.write')], ['exec', t('k.exec')], ['tool', t('k.tool')], ['media', t('k.media')]].map(function (o) { return h('option', { value: o[0] }, o[1]); }));
    var convIn = h('input.input.input--sm', { placeholder: t('au.convFilter'), onchange: function () { f.conversation = convIn.value.trim(); load(true); } });
    var note = h('div.small.muted'), table = h('div'), more = h('div.btn-row');
    sh.tools.appendChild(UI.btn('', 'refresh', function () { load(true); }, 'ghost icon'));
    UI.mount(el, h('div.callout', UI.icon('info'), ' ', t('au.note')), h('div.row.ai-audit__filters', userSel, kindSel, convIn, note),
      UI.card(t('n.audit'), table, null, true), more);

    function calls(e) {
      if (!e.calls || !e.calls.length) return '—';
      return h('details.ai-fold', h('summary.small', e.calls.length + (e.more_calls ? '+' + e.more_calls : '') + ' · ' + e.calls.map(function (c) { return c.tool; }).slice(0, 3).join(', ')),
        h('div', h('ul.small.ai-audit__calls', e.calls.map(function (c) {
          return h('li' + (c.error ? '.ai-err' : ''), h('code', c.tool), c.args ? h('pre.ai-pre', c.args) : null);
        }), e.more_calls ? h('li.muted', t('au.moreCalls', { n: e.more_calls })) : null)));
    }
    function proposal(e) {
      var p = e.proposal;
      if (!p) return '—';
      return h('details.ai-fold', h('summary.small', h('code', p.id), ' · ' + (p.steps || []).length),
        h('div', h('ol.small.ai-prop__steps', (p.steps || []).map(function (s) { return h('li', word(UI, 'tool.' + s.tool), ': ', s.summary); })),
          p.changed && p.changed.length ? h('div.small.muted', t('pr.changes', { members: p.changed.join(', ') })) : null));
    }
    // failureAsk is Ask AI on an entry that failed, was refused or expired: the panel explains it and what to do, an
    // exec's failure through the admin-ops skill, which knows the Admin API's paths and how to read and retry them. The
    // Audit log is a record, but its failures are exactly where the person wants to know why. / failureAsk 为失败、被拒绝
    // 或过期的记录提供“问 AI”：由面板解释原因与处理办法；exec 的失败交给 admin-ops 技能，它知道管理 API 的路径以及如何重读与重试。
    // 审计日志是记录，但其中的失败正是用户想知道原因之处。
    function failureAsk(e) {
      if (['failed', 'refused', 'expired', 'error'].indexOf(e.outcome) < 0) return null;
      if (!window.FitAI || !FitAI.askButton) return null;
      var skill = e.kind === 'exec' ? 'admin-ops' : 'explain';
      return FitAI.askButton(function () {
        return { skill: skill, message: t('au.ask'), inputs: { error: [e.outcome, e.detail || ''].filter(Boolean).join(': ') },
          selection: { kind: e.kind, user: e.user, conversation: e.conversation, outcome: e.outcome, detail: e.detail,
            tool: e.tool, members: e.members, version: e.version, proposal: e.proposal, method: e.method, path: e.path, status: e.status } };
      }, { label: false });
    }
    // written shows a write's tool and the config's members it writes. / written 显示写入的工具与它写入的配置成员。
    function written(e) {
      if (!e.tool) return '—';
      return h('span', h('code.small', e.tool), e.members && e.members.length ? h('div.small.muted', t('au.members', { members: e.members.join(', ') })) : null);
    }
    // requested shows an Admin API request an exec entry kept (AuditExec): its method and path, the query, the member it
    // ran on and the status the API answered. / requested 显示 exec 记录保留的管理 API 请求：方法、路径、查询、执行的成员以及
    // API 应答的状态码。
    function requested(e) {
      if (e.kind !== 'exec') return '—';
      return h('span',
        UI.badge(e.method || '', e.method === 'GET' ? 'ok' : 'warn', true), ' ', h('code.small', e.path || ''),
        e.query ? h('div.small.muted', h('code.small', e.query)) : null,
        e.member ? h('div.small.muted', t('au.member', { member: e.member })) : null,
        e.status ? h('div.small.muted', t('au.status'), ' ', UI.badge(String(e.status), e.status >= 400 ? 'danger' : 'ok')) : null);
    }
    function draw() {
      UI.mount(table, UI.table([
        { label: t('au.time'), render: function (e) { return h('span.small', UI.fmtTime(Math.floor(e.at / 1000))); } },
        { label: t('au.user'), render: function (e) {
          return h('span', h('b', e.user), e.owner ? h('div.small.muted', t('au.for', { user: e.owner })) : null,
            e.source === 'mcp' ? h('div.small.muted', t('au.mcp', { token: e.token || '' })) : null,
            e.source === 'workbench' ? h('div.small.muted', t('au.workbench')) : null);
        } },
        { label: t('au.kind'), render: function (e) { return h('span', UI.badge(word(UI, 'k.' + e.kind)), e.skill ? h('div.small.muted', t('au.skill', { skill: e.skill })) : null); } },
        { label: t('au.conv'), render: function (e) { return e.conversation ? h('code.small', e.conversation.slice(0, 8)) : '—'; } },
        { label: t('au.calls'), render: calls },
        { label: t('au.proposal'), render: proposal },
        { label: t('au.write'), render: written },
        { label: t('au.exec'), render: requested },
        { label: t('au.outcome'), render: function (e) {
          return h('span', UI.badge(word(UI, 'o.' + e.outcome), KIND[e.outcome] || '', true), e.detail ? h('div.small.muted.ai-audit__detail', e.detail) : null,
            failureAsk(e));
        } },
        { label: t('au.version'), render: function (e) { return e.version ? h('a', { href: '#/sys.versions' }, '#' + e.version) : '—'; } }
      ], rows, { empty: t('au.none') }));
    }
    // load reads a page: from the latest with fresh, else the next older one. / 读取一页：fresh 时从最新开始，否则读更早的一页。
    function load(fresh) {
      var q = ['limit=100'];
      if (f.user) q.push('user=' + encodeURIComponent(f.user));
      if (f.kind) q.push('kind=' + encodeURIComponent(f.kind));
      if (f.conversation) q.push('conversation=' + encodeURIComponent(f.conversation));
      if (!fresh && last) q.push('before=' + last);
      UI.api('GET', '/api/audit?' + q.join('&')).then(function (b) {
        if (fresh) rows = [];
        rows = rows.concat(b.entries || []);
        last = rows.length ? rows[rows.length - 1].seq : 0;
        if (userSel.options.length === 0) {
          UI.mount(userSel, [h('option', { value: '' }, t('au.all'))].concat((b.users || []).map(function (u) { return h('option', { value: u }, u); })));
        }
        note.textContent = (b.kept ? t('au.kept', { max: b.max }) : t('au.notKept', { max: b.max }));
        draw();
        UI.mount(more, (b.entries || []).length === 100 ? UI.btn(t('au.more'), 'history', function () { load(false); }, 'sm') : null);
      }, function (e) { UI.mount(table, h('div.callout.callout--danger', e.message)); });
    }
    load(true);
  }

  window.FitAI = window.FitAI || {};
  window.FitAI.auditPage = auditPage;
})();
