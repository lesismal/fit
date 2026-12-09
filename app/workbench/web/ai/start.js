// The assistant's Start page (ai, page start): what the assistant is, whether it is on, and what is left before it can be
// turned on. Off, the steps are the store that keeps the switch, a provider with a model, the default model, and the
// switch itself; each link opens the Settings page. On, it shows the model and the user's level and the way in: the
// panel's Ask AI button, the Functions list and the Settings page. The switch is the same one the Settings page has
// (POST /api/state), and takes effect at once. / 助手的“开始”页（ai 模块的 start 页）：助手是什么、是否已开启、开启前还缺什么。
// 关闭时按步骤列出保存开关的 store、带模型的提供方、默认模型与开关本身，各步链接到设置页；开启后显示模型与用户级别，以及入口：
// 面板的“问 AI”、功能列表与设置页。开关与设置页的是同一个（POST /api/state），立即生效。
(function () {
  'use strict';

  UI.addI18n({
    'en': {
      'n.start': 'Start', 'go.off': 'The assistant is off. Turn it on when these are ready:',
      'go.on': 'The assistant is on.', 'go.ready': 'Ready',
      'go.store': 'admin.store keeps the switch, the keys and the conversations', 'go.storeOk': 'admin.store is set',
      'go.storeNo': 'No admin.store: the switch cannot be kept. Set admin.store in the bootstrap config and restart fit.',
      'go.providers': 'At least one model provider', 'go.providersOk': '{n} provider(s)', 'go.providersNo': 'No provider yet.',
      'go.model': 'A default model', 'go.modelOk': '{provider} / {model}', 'go.modelNo': 'No model yet: add one to a provider.',
      'go.switch': 'Turn it on here', 'go.enable': 'Turn on the assistant', 'go.addProvider': 'Add a provider',
      'go.settings': 'Settings', 'go.functions': 'Functions', 'go.ask': 'Ask the assistant', 'go.next': 'Next',
      'go.level': 'Your level: {level}', 'go.modelLine': 'Model: {provider} / {model}',
      'go.onHint': 'The Ask AI button is in the top bar of every page, and Ctrl+J (⌘J) opens the panel.',
      'go.enabled': 'The assistant was turned on. The change took effect at once.',
      'go.err': 'Could not turn it on: {err}', 'go.what': 'It reads this fit through read-only tools, drafts changes on a page or proposes them as a diff, and never saves anything itself.'
    },
    'zh-CN': {
      'n.start': '开始', 'go.off': '助手尚未开启。准备好以下各项后即可开启：',
      'go.on': '助手已开启。', 'go.ready': '已就绪',
      'go.store': 'admin.store 保存开关、密钥与对话', 'go.storeOk': '已配置 admin.store',
      'go.storeNo': '未配置 admin.store：开关无法保存。请在启动配置中设置 admin.store 并重启 fit。',
      'go.providers': '至少一个模型提供方', 'go.providersOk': '{n} 个提供方', 'go.providersNo': '尚无提供方。',
      'go.model': '默认模型', 'go.modelOk': '{provider} / {model}', 'go.modelNo': '尚无模型：请为提供方添加模型。',
      'go.switch': '在此开启', 'go.enable': '开启助手', 'go.addProvider': '添加提供方',
      'go.settings': '设置', 'go.functions': '功能', 'go.ask': '问助手', 'go.next': '下一步',
      'go.level': '你的级别：{level}', 'go.modelLine': '模型：{provider} / {model}',
      'go.onHint': '每个页面的顶栏都有“问 AI”按钮，Ctrl+J（⌘J）打开面板。',
      'go.enabled': '助手已开启，改动立即生效。',
      'go.err': '开启失败：{err}', 'go.what': '它通过只读工具读取本 fit，在页面上起草修改或把修改整理成差异提案，自己从不保存任何内容。'
    }
  }, 'ai');

  function startPage(UI, sh) {
    var h = UI.h, t = UI.t;
    var el = sh.page('start', t('n.start'));
    UI.mount(sh.tools, UI.btn(t('refresh'), 'refresh', function () { load(); }, 'ghost sm'));

    function link(href, icon, label) { return h('a.btn.btn--ghost.btn--sm', { href: href }, UI.icon(icon), label); }
    function modelOf(S) {
      if (S.default_model && S.default_model.model) return { provider: S.default_model.provider, model: S.default_model.model };
      var p = (S.providers || [])[0], m = p && (p.models || [])[0];
      return m ? { provider: p.name, model: m.name } : null;
    }

    function draw(v, info) {
      var S = (v && v.settings) || {}, provs = S.providers || [], model = modelOf(S), err = h('div');
      var steps = [];
      function step(ok, label, note, action) {
        steps.push(h('div.form-row', h('span', { style: { width: '22px' } }, UI.badge(ok ? '✓' : '✗', ok ? 'ok' : 'warn')),
          h('div.grow', h('div', h('b', label)), h('div.small.muted', note)), action || null));
      }
      if (!v.enabled) {
        step(v.store, t('go.store'), v.store ? t('go.storeOk') : t('go.storeNo'), null);
        step(provs.length > 0, t('go.providers'), provs.length ? t('go.providersOk', { n: provs.length }) : t('go.providersNo'),
          link('#/ai/settings', 'settings', t('go.addProvider')));
        step(!!model, t('go.model'), model ? t('go.modelOk', model) : t('go.modelNo'), link('#/ai/settings', 'settings', t('go.settings')));
        var en = h('button.btn.btn--primary', { type: 'button', disabled: !(v.store && model) }, UI.icon('play'), t('go.enable'));
        en.onclick = function () {
          err.textContent = '';
          UI.busy(en, UI.api('POST', '/api/state', { enabled: true, version: v.version })).then(function () {
            UI.toast(t('go.enabled'));
            if (window.WB && WB.refresh) WB.refresh();
          }, function (e) {
            err.textContent = t('go.err', { err: (e && e.message) || String(e) });
          });
        };
        steps.push(h('div.form-row', h('span', { style: { width: '22px' } }, UI.badge('→', 'primary')),
          h('div.grow', h('div', h('b', t('go.switch'))), h('div.small.muted', t('go.onHint'))), en));
        UI.mount(el, h('div.stack', h('div.callout.callout--warn', UI.icon('sparkle'), ' ', t('go.off')),
          h('div.card', h('div.card__body.stack', steps)), err, h('div.small.muted', t('go.what'))));
        return;
      }
      var lv = (info && info.level) || '—';
      UI.mount(el, h('div.stack', h('div.callout.callout--ok', UI.icon('check'), ' ', t('go.on')),
        h('div.card', h('div.card__body.stack',
          model ? h('div', t('go.modelLine', model)) : h('div', t('go.modelNo')),
          h('div.small.muted', t('go.level', { level: lv })), h('div.small.muted', t('go.onHint')),
          h('div.row', link('#/ai/settings', 'settings', t('go.settings')), link('#/ai/functions', 'code', t('go.functions'))))),
        err, h('div.small.muted', t('go.what'))));
    }

    function load() {
      UI.mount(el, h('div.row', h('span.spinner'), h('span.muted', t('loading'))));
      Promise.all([UI.api('GET', '/api/settings'), UI.api('GET', '/api/tools')]).then(function (r) {
        if (!document.body.contains(el)) return;
        draw(r[0] || {}, r[1] || {});
      }, function (e) {
        if (!document.body.contains(el) || (e && e.status === 401)) return;
        UI.mount(el, h('div.callout.callout--danger', (e && e.message) || String(e)));
      });
    }
    load();
  }

  window.FitAI = window.FitAI || {};
  window.FitAI.startPage = startPage;
})();
