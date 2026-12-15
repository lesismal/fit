// The assistant's chat panel: a button in the top bar of every page, while the console serves the module ai, the
// assistant is on and the user's level is not off, opens a panel beside the page. A message goes to POST /api/chat with the page shown (WB.page)
// and the text selected on it as context, and the answer streams back as SSE events (text, thinking, tool_call,
// tool_result, ask, usage, summary, then end or error): the text is drawn as Markdown as it comes, each tool call is a
// folded row with its arguments and its result, an ask_user question is a row of buttons whose choice goes back as the
// call's result. Stop ends the answer (POST /api/chat/stop), retry answers the last message again, and the user's
// conversations (GET /api/conversations, GET and DELETE /api/conversations/{id}) are picked, started anew or deleted in
// the panel's head. Markdown is built as DOM nodes, never as HTML, so nothing a model writes runs on the page. A
// conversation's pending proposal (the propose tools' steps, I126) is shown above the composer, with Apply, which asks
// again in a dialog with the whole diff, and Discard (ai/proposals.js). A skill (I127) is picked with the Skills button or
// by typing /name at the start of the message, which shows the enabled skills that match: the chip above the composer
// says which the conversation runs, its × stops it, and the message goes with "skill" when the chip changed it. A skill
// the assistant loads itself (skill_load) comes as the event skill and sets the chip. FitAI.useSkill(name, {message,
// inputs, send}) opens the panel on a new conversation with a skill picked, and with send sends the message at once,
// for the pages' Ask AI buttons (I128, ai/ask.js), which the panel shows or hides with the user's level. The page's
// editor, when it has one (WB.editor), goes with the page as editable; a page tool's call (I154) comes as the event
// page_call, is run on the page shown (WB.pageTool), which drafts into its editor and forms and never saves, and its
// answer goes back with POST /api/chat/page as the call's result.
//
// 助手的对话面板：控制台提供 ai 模块、助手已开启且用户级别不是 off 时，每个页面的顶栏都有一个按钮，点开后面板显示在页面旁。消息连同当前
// 页面（WB.page）与页面上选中的文字作为上下文发往 POST /api/chat，回答以 SSE 事件流回（text、thinking、tool_call、
// tool_result、ask、usage、summary，最后为 end 或 error）：文字按 Markdown 随到随画，每次工具调用为一行可展开的记录（参数与
// 结果），ask_user 的问题显示为一排按钮，所选即该调用的结果。停止会结束回答（POST /api/chat/stop），重试会重新回答最后一条
// 消息；用户的对话（GET /api/conversations、GET 与 DELETE /api/conversations/{id}）在面板头部选择、新建或删除。Markdown
// 以 DOM 节点构建，从不作为 HTML 插入，模型写的任何内容都不会在页面上执行。对话的待处理提案（提案工具的各步骤，I126）显示在
// 输入框上方，带“应用”（会再弹出含完整差异的对话框确认）与“丢弃”（ai/proposals.js）。技能（I127）可用“技能”按钮选择，或在
// 消息开头输入 /name，面板会列出匹配的已启用技能：输入框上方的标签显示对话运行的技能，点 × 停止使用；标签有变化时消息带上 "skill"。
// 助手自行加载的技能（skill_load）以 skill 事件到达并更新标签。FitAI.useSkill(name, {message, inputs, send}) 以选好的技能打开面板并
// 新建对话，带 send 时立即发送消息，供各页面的“问 AI”按钮使用（I128，ai/ask.js），面板按用户级别显示或隐藏这些按钮。页面有编辑器时（WB.editor），其声明作为 editable 随页面发送；页面工具的调用
// （I154）以 page_call 事件到达，在当前页面上执行（WB.pageTool）：只起草到页面的编辑器与表单、从不保存，其应答经
// POST /api/chat/page 作为该调用的结果返回。
(function () {
  'use strict';

  UI.addI18n({
    'en': {
      'p.open': 'Assistant', 'p.close': 'Close the assistant', 'p.new': 'New conversation', 'p.delete': 'Delete this conversation',
      'p.deleteQ': 'Delete the conversation “{title}”?', 'p.pick': 'Conversations', 'p.untitled': 'New conversation',
      'p.placeholder': 'Ask about this fit: a route, an upstream, a log error…  (Enter sends, Shift+Enter a new line)',
      'p.send': 'Send', 'p.stop': 'Stop', 'p.retry': 'Retry', 'p.page': 'Send this page as context: {title}',
      'p.pageNone': 'Send this page as context', 'p.today': '{n} tokens today', 'p.model': 'Model: {model}',
      'p.noModel': 'No model is set: add a provider and a model on the Settings page.', 'p.off': 'The assistant is off for you.',
      'p.noTools': 'This model calls no tools: it answers without reading this fit.',
      'p.empty': 'Ask about what this fit runs: the assistant reads the config, its status, metrics and logs through read-only tools, and never changes anything itself.',
      'p.thinking': 'Thinking', 'p.args': 'Arguments', 'p.result': 'Result', 'p.running': 'running…', 'p.waiting': 'waiting for your choice', 'p.failed': 'failed',
      'p.cut': 'cut to its bound', 'p.stopped': 'Stopped.', 'p.summary': 'The earlier turns are summarized for the model from here on.',
      'p.summarized': 'The turns above are summarized for the model.', 'p.chose': 'Chose: {choice}', 'p.limit.max_tool_calls': 'The answer reached its limit of tool calls.',
      'p.limit.max_tokens_per_day': 'Today\'s tokens are spent.', 'p.kept': 'Conversations are kept in the store, encrypted.',
      'p.notKept': 'Without admin.store, conversations last until fit restarts.', 'p.copy': 'Copy', 'p.you': 'You',
      'p.step': 'Added to the proposal — {tool}: {summary}',
      'p.writeTitle': 'Write', 'p.writeRev': 'revision {n}',
      'p.writeChecks': 'checks', 'p.writeProblems': 'does not check',
      'p.writeMembers': 'Changes: {members}', 'p.writeDiff': 'Diff',
      'p.writeApply': 'Apply', 'p.writeCancel': 'Cancel',
      'p.writeWait': 'Nothing has changed yet: Apply saves it as a new config version; Cancel leaves the config as it is.',
      'p.execTitle': 'Admin API request', 'p.execWait': 'Nothing has been sent yet: Apply sends this one request to the Admin API; Cancel sends nothing.',
      'p.execQuery': 'Query', 'p.execMember': 'Member: {member}', 'p.execBody': 'Body ({format})', 'p.execIfMatch': 'If-Match: {etag}',
      'p.execOk': 'the API answered {status}', 'p.execBad': 'the request failed', 'p.execCancelledWord': 'cancelled',
      'p.execDone': 'The Admin API answered {status}: {summary}', 'p.execCancelled': 'Cancelled, nothing was sent: {summary}',
      'p.execFailed': 'The request failed: {summary} ({error})',
      'p.execAsk': 'Explain this failure and what to do about it.',
      'tool.admin_exec': 'Admin API request',
      'p.writeSaved': 'Saved as config version {n}.',
      'p.pageSaved': 'Saved the page as config version {n}.',
      'p.writeApplied': 'Saved as config version {n}: {summary}',
      'p.writeCancelled': 'Cancelled, nothing changed: {summary}',
      'p.writeExpired': 'Not saved, the config changed since it was checked: {summary}',
      'p.writeFailed': 'Not saved: {summary} ({error})',
      'tool.config_write': 'Config write',
      'p.st.wait': 'Thinking…', 'p.st.think': 'Thinking…', 'p.st.write': 'Writing the answer…', 'p.st.tool': 'Running {tool}…',
      'p.st.page': 'Working on the page…', 'p.filled': 'Filled {n} field(s) on the page, marked and not saved: check them, then Save, review and confirm.', 'p.st.read': 'Reading the results…', 'p.st.time': '{n}s',
      'p.skills': 'Skills', 'p.skillsHint': 'Pick a skill, or type /name at the start of a message', 'p.noSkill': 'No skill: the assistant picks one when it fits',
      'p.clearSkill': 'Stop using this skill', 'p.skillLoaded': 'The assistant loaded the skill {skill}.', 'p.noMatch': 'No enabled skill matches.',
      'p.onPage': 'on the page…', 'p.drafted': 'Drafted on the page, not saved: review it there, then Save and apply — or revert it.',
      'p.reverted': 'The assistant\'s draft was taken off the page.',
      'p.skillOff': 'The skill {skill} is not enabled: the assistant answers without it.',
      'p.launch': 'Ask AI', 'p.title': 'AI Assistant', 'p.shortcut': 'Open or close the assistant ({key})',
      'p.expand': 'Widen the panel', 'p.shrink': 'Narrow the panel', 'p.resize': 'Drag to resize the panel',
      'p.hello': 'How can I help with this fit?',
      'p.can.read': 'I read the running config, status, metrics and logs through read-only tools, and explain what I find.',
      'p.can.edit': 'I can also draft changes on the page you have open; you review them and save.',
      'p.can.propose': 'I can also propose config changes as a reviewable diff; nothing applies until you approve.',
      'p.can.apply': 'I can also apply proposals you approve.',
      'p.can.write': 'I can also save changes myself; every save asks you to confirm before it takes effect.',
      'p.tips': 'Enter sends · Shift+Enter new line · /name picks a skill · {key} toggles this panel',
      'p.try': 'Try', 'p.ctxPage': 'Page: {title}', 'p.ctxPageOff': 'Page not sent', 'p.ctxSel': 'Selection · {n} chars', 'p.ctxSelX': 'Do not send the selection',
      'p.ctxTitle': 'What goes with your message', 'p.askSel': 'Ask AI about the selection',
      'sg.page': 'Explain what this page shows and anything that looks wrong.',
      'sg.health': 'Is everything healthy right now? Check listeners, upstreams and recent errors.',
      'sg.errors': 'Summarize the errors in the logs from the last hour and their likely causes.',
      'sg.route': 'Walk me through how a request to / is routed and which handler serves it.',
      'sg.tls': 'Which certificates expire soon, and how are they renewed?',
      'sg.config': 'Review this config for mistakes, risky settings and missing limits.',
      'sg.engine': 'Which ports does fit listen on and what does each serve?',
      'sg.cluster': 'Which members are drifting or unhealthy, and why?',
      'sg.media': 'Check the media library: failed probes, missing posters or subtitles.',
      'sg.bt': 'Which torrents are stalled, and what is limiting them?',
      'sg.sync': 'Which sync pipelines lag or have dead letters, and why?',
      'sg.webdav': 'Why is this WebDAV share refusing clients, or is a file left locked?',
      'sg.sel': 'Explain the selected text.',
      'off.title': 'AI assistant — not turned on', 'off.side': 'AI assistant', 'off.badge': 'off',
      'off.what': 'The assistant answers questions about this fit — routes, upstreams, certificates, metrics, log errors — by reading the running config and status through read-only tools. It can draft changes on a page or propose them as a diff for you to approve; it never saves anything itself.',
      'off.how': 'To turn it on, add admin.assistant (beside admin.console) to the bootstrap config with at least one model provider, then restart fit. Keys can be kept in the store from the assistant\'s Settings page later.',
      'off.docs': 'Read the docs', 'off.copy': 'Copy the example',
      'off.now': 'The assistant is off. Turn it on in Assistant → Settings: add a provider and a model, then switch it on. The change takes effect at once.',
      'off.settings': 'Open Settings', 'off.on': 'Turn on'
    },
    'zh-CN': {
      'p.open': '助手', 'p.close': '关闭助手', 'p.new': '新对话', 'p.delete': '删除此对话',
      'p.deleteQ': '删除对话“{title}”？', 'p.pick': '对话', 'p.untitled': '新对话',
      'p.placeholder': '询问本 fit 的情况：某个路由、上游、日志错误……（Enter 发送，Shift+Enter 换行）',
      'p.send': '发送', 'p.stop': '停止', 'p.retry': '重试', 'p.page': '将本页作为上下文发送：{title}',
      'p.pageNone': '将本页作为上下文发送', 'p.today': '今日已用 {n} 个 token', 'p.model': '模型：{model}',
      'p.noModel': '尚未设置模型：请在设置页添加提供方与模型。', 'p.off': '你的助手级别为关闭。',
      'p.noTools': '此模型不调用工具：它不读取本 fit 的情况就回答。',
      'p.empty': '询问本 fit 运行的情况：助手通过只读工具读取配置、状态、指标与日志，自己从不做任何修改。',
      'p.thinking': '思考', 'p.args': '参数', 'p.result': '结果', 'p.running': '运行中…', 'p.waiting': '等待你的选择', 'p.failed': '失败',
      'p.cut': '已截断至上限', 'p.stopped': '已停止。', 'p.summary': '从这里起，之前的轮次以摘要提供给模型。',
      'p.summarized': '以上轮次以摘要提供给模型。', 'p.chose': '已选择：{choice}', 'p.limit.max_tool_calls': '本次回答已达到工具调用次数上限。',
      'p.limit.max_tokens_per_day': '今日的 token 已用完。', 'p.kept': '对话加密保存在 store 中。',
      'p.notKept': '未配置 admin.store：对话只保留到 fit 重启。', 'p.copy': '复制', 'p.you': '你',
      'p.step': '已加入提案 — {tool}：{summary}',
      'p.writeTitle': '写入', 'p.writeRev': '修订 {n}',
      'p.writeChecks': '检查通过', 'p.writeProblems': '检查未通过',
      'p.writeMembers': '改动：{members}', 'p.writeDiff': '差异',
      'p.writeApply': '应用', 'p.writeCancel': '取消',
      'p.writeWait': '尚未做任何改动：应用会保存为新的配置版本；取消则保持配置不变。',
      'p.execTitle': '管理 API 请求', 'p.execWait': '尚未发送任何请求：应用会把这一条请求发给管理 API；取消则什么都不发送。',
      'p.execQuery': '查询', 'p.execMember': '成员：{member}', 'p.execBody': '请求体（{format}）', 'p.execIfMatch': 'If-Match：{etag}',
      'p.execOk': '已返回 {status}', 'p.execBad': '请求失败', 'p.execCancelledWord': '已取消',
      'p.execDone': '管理 API 返回 {status}：{summary}', 'p.execCancelled': '已取消，未发送任何请求：{summary}',
      'p.execFailed': '请求失败：{summary}（{error}）',
      'p.execAsk': '解释这次失败以及应如何处理。',
      'tool.admin_exec': '管理 API 请求',
      'p.writeSaved': '已保存为配置版本 {n}。',
      'p.pageSaved': '已把页面保存为配置版本 {n}。',
      'p.writeApplied': '已保存为配置版本 {n}：{summary}',
      'p.writeCancelled': '已取消，未做改动：{summary}',
      'p.writeExpired': '未保存，配置已在其校验之后发生变化：{summary}',
      'p.writeFailed': '未保存：{summary}（{error}）',
      'tool.config_write': '配置写入',
      'p.st.wait': '思考中…', 'p.st.think': '思考中…', 'p.st.write': '正在回答…', 'p.st.tool': '正在调用 {tool}…',
      'p.st.page': '正在页面上操作…', 'p.filled': '已在页面上填写 {n} 个字段（已标出，未保存）：请核对后点“保存”，审核并确认。', 'p.st.read': '正在分析结果…', 'p.st.time': '{n} 秒',
      'p.skills': '技能', 'p.skillsHint': '选择一个技能，或在消息开头输入 /name', 'p.noSkill': '未选技能：合适时助手会自行选择',
      'p.clearSkill': '停止使用此技能', 'p.skillLoaded': '助手加载了技能 {skill}。', 'p.noMatch': '没有匹配的已启用技能。',
      'p.onPage': '在页面上执行…', 'p.drafted': '已起草到页面上，尚未保存：请在页面上检查，然后“保存并应用”，或撤回。',
      'p.reverted': '已从页面上撤回助手的草稿。',
      'p.skillOff': '技能 {skill} 未启用：助手将不使用它来回答。',
      'p.launch': '问 AI', 'p.title': 'AI 助手', 'p.shortcut': '打开或关闭助手（{key}）',
      'p.expand': '加宽面板', 'p.shrink': '收窄面板', 'p.resize': '拖动调整面板宽度',
      'p.hello': '关于这个 fit，有什么可以帮你？',
      'p.can.read': '我通过只读工具读取运行中的配置、状态、指标与日志，并解释发现的问题。',
      'p.can.edit': '我还可以在你打开的页面上起草修改，由你检查后保存。',
      'p.can.propose': '我还可以把配置修改整理成可审阅的差异提案；你批准之前不会生效。',
      'p.can.apply': '我还可以应用你批准的提案。',
      'p.can.write': '我还可以自行保存修改：每次保存前都会先请你确认，确认后才生效。',
      'p.tips': 'Enter 发送 · Shift+Enter 换行 · /名称 选择技能 · {key} 开关面板',
      'p.try': '试试', 'p.ctxPage': '页面：{title}', 'p.ctxPageOff': '不发送页面', 'p.ctxSel': '选中内容 · {n} 字', 'p.ctxSelX': '不发送选中内容',
      'p.ctxTitle': '随消息发送的上下文', 'p.askSel': '就选中内容问 AI',
      'sg.page': '解释这个页面显示的内容，以及看起来不对的地方。',
      'sg.health': '现在一切正常吗？检查监听端口、上游和最近的错误。',
      'sg.errors': '总结最近一小时日志中的错误及其可能原因。',
      'sg.route': '带我看一下到 / 的请求如何路由、由哪个处理器响应。',
      'sg.tls': '哪些证书快到期了？它们如何续期？',
      'sg.config': '检查这份配置：有没有错误、有风险的设置或缺少的限制。',
      'sg.engine': 'fit 监听了哪些端口？每个端口提供什么？',
      'sg.cluster': '哪些成员出现漂移或不健康？原因是什么？',
      'sg.media': '检查媒体库：探测失败、缺少海报或字幕的条目。',
      'sg.bt': '哪些种子停滞了？是什么在限制它们？',
      'sg.sync': '哪些同步管道有延迟或死信？原因是什么？',
      'sg.webdav': '这个 WebDAV 共享为什么拒绝客户端？或者有文件被锁住了吗？',
      'sg.sel': '解释选中的内容。',
      'off.title': 'AI 助手 —— 尚未开启', 'off.side': 'AI 助手', 'off.badge': '未开启',
      'off.what': '助手回答关于本 fit 的问题——路由、上游、证书、指标、日志错误——它通过只读工具读取运行中的配置与状态。它可以在页面上起草修改，或把修改整理成差异提案供你批准；它自己从不保存任何内容。',
      'off.how': '开启方法：在启动配置中（admin.console 旁）加入 admin.assistant，至少配置一个模型提供方，然后重启 fit。之后可在助手的“设置”页把密钥保存到 store。',
      'off.docs': '阅读文档', 'off.copy': '复制示例',
      'off.now': '助手已关闭。请在“助手 → 设置”中开启：添加提供方与模型，然后打开开关；改动立即生效。',
      'off.settings': '打开设置', 'off.on': '开启'
    }
  }, 'ai');

  var h = UI.h;

  // ---- Markdown, as DOM nodes / Markdown（构建为 DOM 节点）----
  // safeHref allows links to the web and to the workbench's own pages only. / 只允许指向网页与工作台自身页面的链接。
  function safeHref(u) { return /^(https?:\/\/|#\/)/i.test(u) ? u : null; }
  // inline draws `code`, **bold**, *italic* and [links](url). / 绘制行内代码、粗体、斜体与链接。
  function inline(s) {
    var out = [], re = /`([^`]+)`|\*\*([^*]+)\*\*|\*([^*\s][^*]*)\*|\[([^\]]+)\]\(([^)\s]+)\)/g, last = 0, m;
    while ((m = re.exec(s))) {
      if (m.index > last) out.push(s.slice(last, m.index));
      if (m[1] != null) out.push(h('code', m[1]));
      else if (m[2] != null) out.push(h('strong', m[2]));
      else if (m[3] != null) out.push(h('em', m[3]));
      else {
        var href = safeHref(m[5]);
        out.push(href ? h('a', { href: href, target: href[0] === '#' ? null : '_blank', rel: 'noopener noreferrer' }, m[4]) : m[0]);
      }
      last = re.lastIndex;
    }
    if (last < s.length) out.push(s.slice(last));
    return out;
  }
  function codeBlock(UI, text, lang) {
    return h('div.ai-code', h('div.ai-code__bar', h('span', lang || 'text'),
      h('button.btn.btn--ghost.btn--sm', { type: 'button', onclick: function () { UI.copy(text); } }, UI.icon('copy'), UI.t('p.copy'))),
      h('pre', h('code', text)));
  }
  var LIST = /^\s*([-*+]|\d+[.)])\s+/;
  function cells(line) { return line.trim().replace(/^\||\|$/g, '').split('|').map(function (c) { return c.trim(); }); }
  // markdown draws text: fenced code (an unclosed fence, as while it streams, runs to the end), headings, lists, quotes,
  // tables, rules and paragraphs. / 绘制 Markdown：代码块（流式输出时未闭合的代码块延续到末尾）、标题、列表、引用、表格、
  // 分隔线与段落。
  function markdown(UI, text) {
    var root = h('div.ai-md'), lines = String(text || '').replace(/\r/g, '').split('\n'), i = 0, para = [];
    function flush() {
      if (!para.length) return;
      var p = h('p');
      para.forEach(function (l, k) { if (k) p.appendChild(h('br')); inline(l).forEach(function (n) { p.append(n); }); });
      root.appendChild(p);
      para = [];
    }
    while (i < lines.length) {
      var l = lines[i], fence = l.match(/^\s*(```|~~~)\s*([\w.+-]*)\s*$/), hd;
      if (fence) {
        flush();
        var code = [];
        for (i++; i < lines.length && !/^\s*(```|~~~)\s*$/.test(lines[i]); i++) code.push(lines[i]);
        i++;
        root.appendChild(codeBlock(UI, code.join('\n'), fence[2]));
      } else if ((hd = l.match(/^(#{1,6})\s+(.*)$/))) {
        flush();
        root.appendChild(h('div.ai-h.ai-h' + Math.min(hd[1].length, 4), inline(hd[2])));
        i++;
      } else if (LIST.test(l)) {
        flush();
        var list = h(/^\s*\d/.test(l) ? 'ol' : 'ul');
        // An item's indented lines that are not items themselves continue it; items indented more than the first are a
        // list inside the item before them. / 条目后缩进且本身不是条目的行是它的延续；比第一项缩进更多的条目构成前一项内的子列表。
        var base = l.match(/^\s*/)[0].length, last = null, sub = null;
        while (i < lines.length && LIST.test(lines[i])) {
          var line = lines[i], ind = line.match(/^\s*/)[0].length, item = line.replace(LIST, '');
          for (i++; i < lines.length && /^\s+\S/.test(lines[i]) && !LIST.test(lines[i]); i++) item += ' ' + lines[i].trim();
          if (ind > base && last) {
            if (!sub) { sub = h(/^\s*\d/.test(line) ? 'ol' : 'ul'); last.appendChild(sub); }
            sub.appendChild(h('li', inline(item)));
          } else {
            last = h('li', inline(item));
            sub = null;
            list.appendChild(last);
          }
        }
        root.appendChild(list);
      } else if (/^\s*>/.test(l)) {
        flush();
        var q = [];
        for (; i < lines.length && /^\s*>/.test(lines[i]); i++) q.push(lines[i].replace(/^\s*>\s?/, ''));
        root.appendChild(h('blockquote', markdown(UI, q.join('\n'))));
      } else if (/^\s*\|.*\|\s*$/.test(l) && /^\s*\|?\s*:?-{2,}/.test(lines[i + 1] || '')) {
        flush();
        var head = cells(l), rows = [];
        for (i += 2; i < lines.length && /^\s*\|.*\|\s*$/.test(lines[i]); i++) rows.push(cells(lines[i]));
        root.appendChild(h('div.table-wrap', h('table.table', h('thead', h('tr', head.map(function (c) { return h('th', inline(c)); }))),
          h('tbody', rows.map(function (r) { return h('tr', r.map(function (c) { return h('td', inline(c)); })); })))));
      } else if (/^\s*(-{3,}|\*{3,})\s*$/.test(l)) {
        flush();
        root.appendChild(h('hr'));
        i++;
      } else if (!l.trim()) {
        flush();
        i++;
      } else {
        para.push(l);
        i++;
      }
    }
    flush();
    return root;
  }

  // pretty shows a tool's arguments or result: JSON indented, anything else as it is. / 美化工具的参数或结果。
  function pretty(s) {
    if (typeof s !== 'string') s = JSON.stringify(s);
    try { return JSON.stringify(JSON.parse(s), null, 2); } catch (e) { return s; }
  }
  // excerpt is a text's first n characters on one line, for a card's summary of a result. / excerpt 取文本单行前 n 个字符，
  // 用作卡片中的结果摘要。
  function excerpt(s, n) {
    s = String(s == null ? '' : s).replace(/\s+/g, ' ').trim();
    return s.length > n ? s.slice(0, n) + '…' : s;
  }

  var CONV_KEY = 'fit_ai_conv';
  function load(k) { try { return sessionStorage.getItem(k) || ''; } catch (e) { return ''; } }
  function save(k, v) { try { if (v) sessionStorage.setItem(k, v); else sessionStorage.removeItem(k); } catch (e) { /* ignore / 忽略 */ } }

  // panel builds the panel inside shell and returns its button for the top bar. / 在 shell 中构建面板，返回顶栏按钮。
  function panel(UI, shell) {
    // Off, the workbench's entry says so and opens the Settings page; there is no panel to build.
    // 关闭时由工作台入口说明并打开设置页，不构建面板。
    if (window.FitAI && FitAI.state && FitAI.state.enabled === false) return null;
    var t = UI.t;
    // skill: the chip's skill; convSkill: the one the conversation runs, as the server says; inputs: a skill's inputs,
    // sent once with it; skills: the enabled skills, read when the panel opens.
    // skill：标签上的技能；convSkill：服务端所说对话运行的技能；inputs：技能的输入，随其发送一次；skills：已启用的技能，打开面板时读取。
    var st = { open: false, loaded: false, conv: load(CONV_KEY), convs: [], streaming: false, ctrl: null, info: null, sendPage: true, last: null,
      skill: '', convSkill: '', inputs: null, skills: null, pickAt: 0, matches: [] };
    var pick = h('select.select.select--sm.ai-pick', { 'aria-label': t('p.pick'), onchange: function () { open(pick.value); if (!pick.value) setSkill(''); } });
    var del = h('button.btn.btn--ghost.btn--icon.btn--sm', { type: 'button', title: t('p.delete'), 'aria-label': t('p.delete'), onclick: remove }, UI.icon('trash'));
    var modelLine = h('span.ai-head__model');
    var expandBtn = h('button.btn.btn--ghost.btn--icon.btn--sm', { type: 'button', title: t('p.expand'), 'aria-label': t('p.expand'), onclick: function () { setWidth(width() > 600 ? 440 : 760); } }, UI.icon('expand'));
    var head = h('div.ai-head', h('span.ai-avatar', UI.icon('sparkle')), h('div.ai-head__text', h('b', t('p.title')), modelLine), expandBtn,
      h('button.btn.btn--ghost.btn--icon.btn--sm', { type: 'button', title: t('p.close') + ' (' + KEY + ')', 'aria-label': t('p.close'), onclick: toggle }, UI.icon('x')));
    var convBar = h('div.ai-convbar', pick,
      h('button.btn.btn--sm', { type: 'button', title: t('p.new'), 'aria-label': t('p.new'), onclick: function () { open(''); setSkill(''); input.focus(); } }, UI.icon('plus'), t('p.new')), del);
    var note = h('div.callout.callout--warn.ai-note', { hidden: true });
    var log = h('div.ai-log', { role: 'log', 'aria-live': 'polite' });
    // The conversation's pending proposal, above the composer (ai/proposals.js draws it). / 对话的待处理提案，显示在输入框上方。
    var propBox = h('div.ai-propbox', { hidden: true });
    // The context that goes with a message: the page shown (a chip that turns it off and on), and the text last selected
    // on the page, kept when the composer takes the focus away from it. / 随消息发送的上下文：当前页面（可开关的标签），以及
    // 页面上最后选中的文字（输入框获得焦点后仍保留）。
    var pageBox = { checked: true };
    var pageLabel = h('span.ellipsis');
    var pageChip = h('button.ai-chip.is-on', { type: 'button', 'aria-pressed': 'true', onclick: function () { setSendPage(!st.sendPage); } }, UI.icon('file'), pageLabel);
    var selChip = h('span.ai-chip.ai-chip--sel', { hidden: true });
    var ctxBar = h('div.ai-ctx', { title: t('p.ctxTitle') }, pageChip, selChip);
    function setSendPage(on) {
      st.sendPage = pageBox.checked = !!on;
      pageChip.classList.toggle('is-on', st.sendPage);
      pageChip.setAttribute('aria-pressed', st.sendPage ? 'true' : 'false');
      context();
    }
    function setPicked(text) {
      st.picked = text ? String(text).slice(0, 4000) : '';
      selChip.hidden = !st.picked;
      if (st.picked) UI.mount(selChip, UI.icon('quote'), h('span.ellipsis', { title: st.picked }, t('p.ctxSel', { n: st.picked.length })),
        h('button.ai-chip__x', { type: 'button', title: t('p.ctxSelX'), 'aria-label': t('p.ctxSelX'), onclick: function () { setPicked(''); input.focus(); } }, UI.icon('x')));
    }
    var input = h('textarea.textarea.ai-input', {
      rows: 3, placeholder: t('p.placeholder'), 'aria-label': t('p.placeholder'),
      onkeydown: function (e) {
        if (pickKey(e)) return;
        if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); submit(); }
      },
      oninput: function () { typed(); }
    });
    var sendBtn = h('button.btn.btn--primary.ai-send', { type: 'button', onclick: function () { if (st.streaming) stop(); else submit(); } });
    var foot = h('div.ai-foot.small.muted');
    // The skill: a button that opens the picker, and the chip of the skill the next message runs.
    // 技能：打开选择器的按钮，以及下一条消息所运行技能的标签。
    var picker = h('div.ai-skillpick', { hidden: true, role: 'listbox', 'aria-label': t('p.skills') });
    var chip = h('span.ai-skillchip');
    var skillBtn = h('button.btn.btn--ghost.btn--sm', { type: 'button', title: t('p.skillsHint'), 'aria-label': t('p.skills'),
      onclick: function () { if (picker.hidden) { st.pickAt = -1; showPicker(''); } else hidePicker(); } }, UI.icon('book'), t('p.skills'));
    var skillBar = h('div.ai-skillbar.small', skillBtn, chip);
    var box = h('aside.ai-panel', { hidden: true, 'aria-label': t('p.open'), onkeydown: function (e) {
      if (e.key !== 'Escape') return;
      if (!picker.hidden) { hidePicker(); return; }
      toggle();
    } },
      h('div.ai-resize', { title: t('p.resize'), onpointerdown: resizeStart }), head, convBar, note, log, propBox,
      h('div.ai-composer', ctxBar, h('div.ai-composewrap', picker, h('div.ai-compose', input, sendBtn)), h('div.ai-composer__bar', skillBar, foot)));
    shell.appendChild(box);
    var button = h('button.btn.ai-launch', { type: 'button', title: t('p.shortcut', { key: KEY }), 'aria-label': t('p.launch'), onclick: toggle },
      UI.icon('sparkle'), h('span.ai-launch__label', t('p.launch')), h('kbd', KEY));
    setWidth(width());
    // The panel's width, dragged on its left edge and kept in this browser. / 面板宽度：拖动左边缘调整，保存在本浏览器中。
    function width() { var w = parseInt(loadLocal(WIDTH_KEY), 10); return w >= 340 ? w : 440; }
    function setWidth(w) {
      w = Math.round(Math.max(340, Math.min(w, Math.max(340, Math.min(1000, window.innerWidth - 320)))));
      shell.style.setProperty('--ai-w', w + 'px');
      document.documentElement.style.setProperty('--ai-w', w + 'px');
      saveLocal(WIDTH_KEY, String(w));
      var wide = w > 600;
      UI.mount(expandBtn, UI.icon(wide ? 'shrink' : 'expand'));
      expandBtn.title = t(wide ? 'p.shrink' : 'p.expand');
    }
    function resizeStart(e) {
      e.preventDefault();
      shell.classList.add('ai-resizing');
      function move(ev) { setWidth(window.innerWidth - ev.clientX); }
      function up() { shell.classList.remove('ai-resizing'); window.removeEventListener('pointermove', move); window.removeEventListener('pointerup', up); }
      window.addEventListener('pointermove', move);
      window.addEventListener('pointerup', up);
    }
    setBusy(false);

    // The button is hidden for a user whose level is off, and so are the pages' Ask AI buttons (ai/ask.js).
    // 级别为 off 的用户看不到按钮，各页面的“问 AI”按钮也一样（ai/ask.js）。
    if (window.FitAI.setAvailable) FitAI.setAvailable(null, shell);
    UI.api('GET', '/api/tools').then(function (info) {
      st.info = info;
      button.hidden = info.level === 'off';
      if (window.FitAI.setAvailable) FitAI.setAvailable(info.level !== 'off', shell);
      showInfo();
    }, function () { /* the panel says so when opened / 打开面板时再提示 */ });

    function showInfo() {
      var i = st.info;
      note.hidden = true;
      if (!i) return;
      var msg = i.level === 'off' ? t('p.off') : !i.model ? t('p.noModel') : !i.use_tools ? t('p.noTools') : '';
      if (msg) { note.textContent = msg; note.hidden = false; }
      modelLine.textContent = i.model ? i.provider + ' / ' + i.model + (i.level ? ' · ' + i.level : '') : '';
      if (!st.conv && log.querySelector('.ai-welcome')) welcome();
    }
    function footer(tokens) {
      var i = st.info || {};
      UI.mount(foot, tokens != null ? t('p.today', { n: tokens }) + ' · ' : '', i.store ? t('p.kept') : t('p.notKept'));
      foot.title = i.model ? t('p.model', { model: i.provider + ' / ' + i.model }) : '';
    }
    function toggle() {
      st.open = !st.open;
      box.hidden = !st.open;
      button.classList.toggle('is-active', st.open);
      shell.classList.toggle('ai-open', st.open);
      document.documentElement.classList.toggle('ai-docked', st.open);
      if (!st.open) { hideAsk(); return; }
      context();
      loadSkills();
      if (!st.loaded) { st.loaded = true; list().then(function () { open(st.conv); }); }
      setTimeout(function () { input.focus(); }, 30);
    }

    // ---- Skills / 技能 ----
    // loadSkills reads the enabled skills, each time the panel opens, as the Skills page may have changed them.
    // loadSkills 每次打开面板时读取已启用的技能（技能页可能已修改它们）。
    function loadSkills() {
      return UI.api('GET', '/api/skills').then(function (b) {
        st.skills = (b.skills || []).filter(function (s) { return s.enabled; });
        drawChip();
      }, function () { st.skills = st.skills || []; });
    }
    function skillOf(name) { return (st.skills || []).filter(function (s) { return s.name === name; })[0]; }
    function skillTitle(name) { var s = skillOf(name); return s && FitAI.skillWords ? FitAI.skillWords(UI, s).title : name; }
    function drawChip() {
      if (!st.skill) { UI.mount(chip, h('span.muted', t('p.noSkill'))); return; }
      UI.mount(chip, h('span.badge.ai-skillchip__on', { title: '/' + st.skill }, UI.icon('book'), ' ', skillTitle(st.skill),
        h('button.ai-skillchip__x', { type: 'button', title: t('p.clearSkill'), 'aria-label': t('p.clearSkill'), onclick: function () { setSkill(''); input.focus(); } }, UI.icon('x'))));
    }
    function setSkill(name, inputs) { st.skill = name || ''; st.inputs = inputs || null; drawChip(); }
    // showPicker lists the enabled skills whose name or title holds filter. / 列出名称或标题包含 filter 的已启用技能。
    function showPicker(filter) {
      var f = String(filter || '').toLowerCase();
      st.matches = (st.skills || []).filter(function (s) {
        var w = FitAI.skillWords ? FitAI.skillWords(UI, s) : s;
        return !f || s.name.indexOf(f) >= 0 || String(w.title).toLowerCase().indexOf(f) >= 0;
      });
      if (st.pickAt >= st.matches.length) st.pickAt = st.matches.length - 1;
      UI.mount(picker, st.matches.length ? st.matches.map(function (s, i) {
        var w = FitAI.skillWords ? FitAI.skillWords(UI, s) : s;
        return h('button.ai-skillpick__item' + (i === st.pickAt ? '.is-active' : ''), { type: 'button', role: 'option', 'aria-selected': i === st.pickAt ? 'true' : 'false',
          onmousedown: function (e) { e.preventDefault(); }, onclick: function () { choose(s); } },
          h('div', h('b', w.title), ' ', h('code.small', '/' + s.name)), h('div.small.muted', w.description));
      }) : h('div.small.muted.ai-skillpick__none', t('p.noMatch')));
      picker.hidden = false;
      var a = picker.querySelector('.is-active');
      if (a && a.scrollIntoView) a.scrollIntoView({ block: 'nearest' });
    }
    function hidePicker() { picker.hidden = true; st.matches = []; }
    // choose picks s: the chip shows it, and a /name typed is taken out of the message. / 选择 s：标签显示它，并去掉已输入的 /name。
    function choose(s) {
      setSkill(s.name);
      input.value = input.value.replace(/^\/[a-z0-9-]*\s*/, '');
      hidePicker();
      input.focus();
    }
    // typed shows the picker while the message is /name and nothing after it. / 消息为 /name 且其后无内容时显示选择器。
    function typed() {
      var m = input.value.match(/^\/([a-z0-9-]*)$/);
      if (!m) { if (!picker.hidden) hidePicker(); return; }
      st.pickAt = 0;
      showPicker(m[1]);
    }
    // pickKey moves through the picker with the arrows, and picks with Enter or Tab. / 方向键在选择器中移动，Enter 或 Tab 选择。
    function pickKey(e) {
      if (picker.hidden || !st.matches.length) return false;
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        st.pickAt = (Math.max(st.pickAt, -1) + (e.key === 'ArrowDown' ? 1 : st.matches.length - 1) + st.matches.length) % st.matches.length;
        showPicker(input.value.match(/^\/([a-z0-9-]*)$/) ? input.value.slice(1) : '');
        return true;
      }
      if ((e.key === 'Enter' || e.key === 'Tab') && !e.shiftKey && !e.isComposing && st.pickAt >= 0) {
        e.preventDefault();
        choose(st.matches[st.pickAt]);
        return true;
      }
      return false;
    }
    // useSkill opens the panel on a new conversation with skill name picked, its inputs and a message filled in; with
    // o.send (an Ask AI button's, I128) the message goes at once, with the page as context, once the enabled skills are
    // read: a skill not enabled is left out, and said so. / useSkill 以选好的技能 name 打开面板并新建对话，预填其输入与
    // 消息；带 o.send 时（“问 AI”按钮，I128）在读取已启用的技能后立即连同页面上下文发送：未启用的技能不使用，并加以说明。
    function useSkill(name, o) {
      o = o || {};
      if (st.streaming) return false;
      if (!st.open) toggle();
      open('');
      setSkill(name, o.inputs);
      if (o.message != null) input.value = o.message;
      setTimeout(function () { input.focus(); }, 30);
      if (o.send && input.value.trim()) {
        setSendPage(true);
        (st.skills ? Promise.resolve() : loadSkills()).then(function () {
          if (st.streaming || st.skill !== name) return;
          var off = !skillOf(name);
          if (off) setSkill('');
          submit();
          if (off) log.insertBefore(h('div.callout.callout--warn.small', t('p.skillOff', { skill: '/' + name })), log.firstChild);
        });
      }
      return true;
    }
    window.FitAI.useSkill = useSkill;
    // context shows which page goes as context. / 显示作为上下文发送的页面。
    function context() {
      var p = window.WB && WB.page ? WB.page() : {};
      pageLabel.textContent = !st.sendPage ? t('p.ctxPageOff') : t('p.ctxPage', { title: p.title || p.crumb || '—' });
      pageChip.title = p.title ? t('p.page', { title: p.title }) : t('p.pageNone');
      if (!st.conv && log.querySelector('.ai-welcome')) welcome();
    }
    window.addEventListener('hashchange', function () { if (st.open) context(); });

    function list() {
      return UI.api('GET', '/api/conversations').then(function (b) {
        st.convs = b.conversations || [];
        footer(b.tokens_today);
        drawPick();
      }, UI.fail);
    }
    function drawPick() {
      var opts = [h('option', { value: '' }, t('p.untitled'))].concat(st.convs.map(function (c) {
        return h('option', { value: c.id, selected: c.id === st.conv }, c.title || c.id);
      }));
      UI.mount(pick, opts);
      pick.value = st.conv || '';
      del.disabled = !st.conv;
    }
    // open shows conversation id, or a new one for '', whose skill is the chip's. / 显示对话 id，'' 表示新对话（技能为标签上的）。
    function open(id) {
      if (st.streaming) return;
      st.conv = id || '';
      st.convSkill = '';
      save(CONV_KEY, st.conv);
      drawPick();
      UI.clear(log);
      drawProposal(null);
      if (!st.conv) { welcome(); return; }
      UI.api('GET', '/api/conversations/' + encodeURIComponent(st.conv)).then(function (c) { drawConversation(c); if (c.proposal) refreshProposal(); }, function (e) {
        if (e && e.status === 404) { open(''); return; }
        UI.fail(e);
      });
    }
    function remove() {
      var c = st.convs.filter(function (x) { return x.id === st.conv; })[0];
      if (!c || st.streaming) return;
      UI.confirm(t('p.deleteQ', { title: c.title }), t('p.delete'), true).then(function (ok) {
        if (!ok) return;
        UI.api('DELETE', '/api/conversations/' + encodeURIComponent(c.id)).then(function () { open(''); setSkill(''); return list(); }, UI.fail);
      });
    }

    // ---- The proposal / 提案 ----
    // refreshProposal reads the conversation's pending proposal, checked on the running config, and draws it.
    // refreshProposal 读取对话的待处理提案（已在运行中的配置上检查）并绘制。
    function refreshProposal() {
      var conv = st.conv;
      if (!conv || !window.FitAI.proposal) { drawProposal(null); return; }
      UI.api('GET', '/api/proposals/' + encodeURIComponent(conv)).then(function (b) {
        if (conv === st.conv) drawProposal(b && b.proposal);
      }, function () { /* the card stays as it was / 卡片保持原样 */ });
    }
    function drawProposal(v) {
      if (!v) { UI.clear(propBox); propBox.hidden = true; return; }
      UI.mount(propBox, FitAI.proposal.card(UI, v, {
        busy: function () { return st.streaming; },
        done: function (view, msg, kind) {
          if (msg) {
            log.appendChild(h('div.callout.small' + (kind === 'ok' ? '.callout--ok' : kind ? '.callout--' + kind : ''), msg));
            scrollDown(true);
          }
          drawProposal(view);
        }
      }));
      propBox.hidden = false;
    }

    // ---- Drawing a conversation / 绘制对话 ----
    // stick: the log follows what comes while it is scrolled to its end, and stays where the user scrolled it else.
    // stick：日志滚动到底部时跟随新内容；用户向上滚动后保持其位置。
    var stick = true;
    log.addEventListener('scroll', function () { stick = log.scrollHeight - log.scrollTop - log.clientHeight < 80; });
    function scrollDown(force) {
      if (force || stick) log.scrollTop = log.scrollHeight;
    }
    function userMsg(text) {
      var el = h('div.ai-msg.ai-msg--user', h('div.ai-bubble', text));
      log.appendChild(el);
      return el;
    }
    // turn is an answer as it is drawn: text, thinking, tools and a question, in the order they come.
    // turn 是正在绘制的一个回答：文字、思考、工具与问题，按到达顺序排列。
    function turn() {
      var el = h('div.ai-msg.ai-msg--bot'), text = null, buf = '', think = null, tools = {}, timer = null;
      log.appendChild(el);
      // status is the live line at the turn's end while the answer is under way: what the assistant is doing and for
      // how long, so a message never looks unanswered. / status 是回答进行中位于本轮末尾的动态状态行：助手正在做什么、
      // 已用多久，免得消息看似无人应答。
      var status = null, label = null, clock = null, since = 0, tick = null;
      function add(node) { el.insertBefore(node, status); }
      function elapsed() { clock.textContent = t('p.st.time', { n: Math.floor((Date.now() - since) / 1000) }); }
      function draw() { timer = null; if (text) UI.mount(text, markdown(UI, buf)); scrollDown(); }
      var T = {
        el: el,
        live: function () { return !!status; },
        // working shows (or changes) the status line; idle removes it. / working 显示或更新状态行；idle 移除它。
        working: function (key, vars) {
          if (!status) {
            label = h('span.ai-status__label', { role: 'status' });
            clock = h('span.ai-status__time');
            status = h('div.ai-status', h('span.typing', h('i'), h('i'), h('i')), label, clock);
            el.appendChild(status);
            since = Date.now();
            elapsed();
            tick = setInterval(elapsed, 1000);
          }
          label.textContent = t(key, vars);
          scrollDown();
        },
        idle: function () {
          if (tick) clearInterval(tick);
          if (status) status.remove();
          status = label = clock = null; tick = null;
        },
        text: function (s) {
          if (status) T.working('p.st.write');
          if (!text) { text = h('div.ai-text'); add(text); buf = ''; }
          buf += s;
          if (!timer) timer = setTimeout(draw, 40);
        },
        flush: function () { if (timer) { clearTimeout(timer); draw(); } },
        think: function (s) {
          if (status) T.working('p.st.think');
          if (!think) {
            think = h('pre.ai-think');
            add(h('details.ai-fold', h('summary', UI.icon('info'), ' ', t('p.thinking')), think));
          }
          think.textContent += s;
        },
        tool: function (id, name, args) {
          T.flush();
          text = null;
          var state = h('span.small.muted', t('p.running')), res = h('pre.ai-pre');
          var d = h('details.ai-fold.ai-tool', h('summary', UI.icon('code'), ' ', h('code', name), ' ', state),
            h('div.small.muted', t('p.args')), h('pre.ai-pre', pretty(args || '{}')), h('div.small.muted', t('p.result')), res);
          add(d);
          tools[id] = { status: state, res: res, d: d };
          if (T.live()) T.working('p.st.tool', { tool: toolName(name) });
          scrollDown();
        },
        // onPage marks a page tool's call as running on the page. / 标记页面工具的调用正在页面上执行。
        onPage: function (id) { if (tools[id]) tools[id].status.textContent = t('p.onPage'); if (T.live()) T.working('p.st.page'); },
        result: function (id, name, content, isErr, cut) {
          var x = tools[id];
          if (!x) { T.tool(id, name, '{}'); x = tools[id]; }
          x.res.textContent = pretty(content);
          x.status.textContent = isErr ? t('p.failed') : cut ? t('p.cut') : '';
          x.d.classList.toggle('is-error', !!isErr);
          if (T.live()) T.working('p.st.read');
          // A rollout plan or an operation a cluster propose tool made, linked to where it starts (ai/plans.js, I153).
          // 集群提案工具生成的发布规划或操作，链接到启动之处（ai/plans.js，I153）。
          var card = window.FitAI && FitAI.resultCard ? FitAI.resultCard(UI, name, content, isErr) : null;
          if (card) x.d.parentNode.insertBefore(card, x.d.nextSibling);
          // A config_write or page_save the person confirmed: its result has the new version, which the chat records.
          // 用户确认后的 config_write 或 page_save：其结果含新版本，在聊天记录中显示。
          if ((name === 'config_write' || name === 'page_save') && !isErr) {
            try {
              var saved = JSON.parse(content);
              if (saved && saved.version) T.note(t(name === 'page_save' ? 'p.pageSaved' : 'p.writeSaved', { n: saved.version }), 'ok');
            } catch (e) { /* not JSON / 非 JSON */ }
          }
        },
        ask: function (ev, live) {
          T.idle();
          T.flush();
          text = null;
          if (tools[ev.id]) tools[ev.id].status.textContent = t('p.waiting');
          var btns = h('div.btn-row');
          (ev.options || []).forEach(function (o) {
            btns.appendChild(h('button.btn.btn--sm', { type: 'button', disabled: !live, onclick: function () {
              Array.prototype.forEach.call(btns.children, function (b) { b.disabled = true; });
              answer(ev.id, o);
            } }, o));
          });
          add(h('div.ai-ask', h('div', markdown(UI, ev.question)), btns));
          scrollDown(true);
        },
        note: function (msg, kind) { T.flush(); text = null; add(h('div.callout.small' + (kind ? '.callout--' + kind : ''), msg)); scrollDown(); },
        // write draws a write the assistant prepared: the card while it waits for the person, or what became of it.
        // write 绘制助手准备好的写入：等待确认时显示确认卡，否则显示其结果。
        write: function (w) {
          if (!w) return;
          T.idle();
          T.flush();
          text = null;
          var s = w.summary || w.tool || '';
          if (w.status === 'pending') {
            add(writeCard(w));
            scrollDown(true);
            return;
          }
          if (isExec(w)) {
            add(execCard(w));
            scrollDown(true);
            return;
          }
          switch (w.status) {
            case 'applied': add(h('div.callout.small.callout--ok', t('p.writeApplied', { n: w.version || 0, summary: s }))); break;
            case 'cancelled': add(h('div.callout.small', t('p.writeCancelled', { summary: s }))); break;
            case 'expired': add(h('div.callout.small.callout--warn', t('p.writeExpired', { summary: s }))); break;
            case 'failed': add(h('div.callout.small.callout--danger', t('p.writeFailed', { summary: s, error: w.error || '' }))); break;
            default: add(h('div.callout.small.callout--warn', t('p.writeWait')));
          }
          scrollDown(true);
        },
        retry: function () {
          add(h('div.btn-row.ai-retry', h('button.btn.btn--sm', { type: 'button', onclick: function (e) { e.currentTarget.parentNode.remove(); retry(T); } },
            UI.icon('refresh'), t('p.retry'))));
        }
      };
      return T;
    }
    // toolName is a tool's name in words when the pages have one, else its own. / 工具的显示名，没有则用其本名。
    function toolName(name) { var k = 'tool.' + name, w = t(k); return w === k ? name : w; }

    // ---- Writes / 写入 ----
    // decideWrite confirms or cancels a write: POST /api/writes/{id}/confirm with the revision and ETag shown, or
    // /cancel with the revision, and hears the answer's status and body. A confirm of a write whose config changed
    // since it was checked comes back 412, and one already decided 409. / decideWrite 确认或取消写入：确认带所见的修订
    // 号与 ETag，取消带修订号；返回应答状态与内容。配置已变的确认返回 412，已决定的写入返回 409。
    function decideWrite(w, action) {
      var body = { conversation: st.conv, revision: w.revision };
      if (action === 'confirm') body.etag = w.base_etag || '';
      return UI.raw('POST', '/api/writes/' + encodeURIComponent(w.id) + '/' + action, body).then(function (r) {
        return r.text().then(function (txt) {
          var b = {};
          try { b = JSON.parse(txt) || {}; } catch (e) { /* not JSON / 非 JSON */ }
          return { status: r.status, body: b };
        });
      });
    }
    // writeDiff draws a write's diff with a tab per format it has. / 为写入的每种差异格式绘制一个标签页。
    function writeDiff(diff) {
      var formats = ['conf', 'yaml', 'json'].filter(function (f) { return diff[f]; });
      if (!formats.length) return null;
      var fmt = formats.indexOf('conf') >= 0 ? 'conf' : formats[0], body = h('div'), bar = h('div');
      function draw() {
        UI.mount(bar, formats.length > 1 ? UI.tabs(formats.map(function (f) { return [f, '.' + f]; }), fmt, function (f) { fmt = f; draw(); }) : null);
        UI.mount(body, window.FitAI && FitAI.proposal ? FitAI.proposal.diff(UI, diff[fmt]) : h('pre.ai-pre', diff[fmt] || ''));
      }
      draw();
      return h('div.ai-difftabs', bar, body);
    }
    // writeCard draws the write a confirm event carries, or one the conversation keeps: its tool and summary, the
    // members it changes, its check, its diff in each format, and Apply or Cancel; a decision redraws the conversation
    // from the server, which shows the version it made or what became of it. admin_exec's Admin API request has its own
    // card (execCard). / writeCard 绘制 confirm 事件携带的写入（或对话保存的写入）：工具与摘要、改动的成员、检查结果、各格式
    // 差异，以及“应用/取消”；决定后从服务器重绘对话，显示生成的版本或结果。admin_exec 的管理 API 请求用单独的卡片（execCard）。
    function writeCard(w) {
      if (isExec(w)) return execCard(w);
      var s = w.summary || '';
      var problems = w.problems && w.problems.length ? h('ul.small.ai-err', w.problems.map(function (x) {
        return h('li', x.path ? h('code', x.path) : null, x.path ? ' ' : '', x.msg);
      })) : null;
      var fold = w.diff && Object.keys(w.diff).length ? h('details.ai-fold', h('summary', UI.icon('code'), ' ', t('p.writeDiff')), writeDiff(w.diff)) : null;
      return h('div.ai-prop.ai-write',
        h('div.ai-prop__head', UI.icon('save'), h('b', t('p.writeTitle')), h('span.small.muted', t('p.writeRev', { n: w.revision || 1 })),
          w.valid ? UI.badge(t('p.writeChecks'), 'ok', true) : UI.badge(t('p.writeProblems'), 'danger', true)),
        h('div.stack.ai-prop__body',
          h('div', h('b', toolName(w.tool)), ' ', h('span', s)),
          w.members && w.members.length ? h('div.small', t('p.writeMembers', { members: w.members.join(', ') })) : null,
          problems,
          fold,
          h('div.small.muted', t('p.writeWait'))),
        writeDecision(w));
    }
    // isExec reports whether a write is admin_exec's Admin API request, which its own card shows. / isExec 判断写入是否为
    // admin_exec 的管理 API 请求（用其专用卡片显示）。
    function isExec(w) { return w.tool === 'admin_exec'; }
    // execCard draws admin_exec's request for the person: the method, the path, the query, the member and the body (in
    // monospace, folded), and while it waits Apply or Cancel; once decided it says the status the Admin API answered and
    // the result, so that a reload of the conversation shows it too. / execCard 绘制 admin_exec 的请求：方法、路径、查询、成员与
    // 请求体（等宽、可折叠），等待时给出“应用/取消”；决定后显示管理 API 应答的状态码与结果，刷新对话后仍可见。
    function execCard(w) {
      var s = w.summary || '', pending = w.status === 'pending', status = w.status_code || 0;
      var badge = pending ? UI.badge(w.method || '', w.method === 'GET' ? 'ok' : 'warn', true)
        : w.status === 'applied' ? UI.badge(t('p.execOk', { status: status }), 'ok', true)
        : w.status === 'failed' ? UI.badge(t('p.execBad'), 'danger', true)
        : UI.badge(t('p.execCancelledWord'), '', true);
      var outcome = pending ? h('div.small.muted', t('p.execWait'))
        : w.status === 'applied' ? h('div.callout.small.callout--ok', t('p.execDone', { status: status, summary: s }))
        : w.status === 'failed' ? h('div.callout.small.callout--danger', t('p.execFailed', { summary: s, error: w.error || '' }))
        : h('div.callout.small', t('p.execCancelled', { summary: s }));
      // A failed request has Ask AI: the admin-ops skill explains it and what to do, with the request and its error.
      // 失败的请求带“问 AI”：由 admin-ops 技能连同请求与错误解释失败及下一步。
      var ask = w.status === 'failed' && window.FitAI && FitAI.askButton ? FitAI.askButton(function () {
        return { skill: 'admin-ops', message: t('p.execAsk'),
          inputs: { error: [w.error || '', w.result || ''].filter(Boolean).join(': ') },
          selection: { method: w.method, path: w.path, query: w.query, member: w.member, status: w.status_code, summary: w.summary } };
      }, { label: false }) : null;
      return h('div.ai-prop.ai-write.ai-exec',
        h('div.ai-prop__head', UI.icon('terminal'), h('b', t('p.execTitle')), h('span.small.muted', t('p.writeRev', { n: w.revision || 1 })), badge),
        h('div.stack.ai-prop__body',
          h('div', h('span', s)),
          h('div.ai-exec__req', h('code', w.method || ''), ' ', h('code', w.path || '')),
          w.query ? h('div.small', h('span.muted', t('p.execQuery')), ' ', h('code', w.query)) : null,
          w.member ? h('div.small', t('p.execMember', { member: w.member })) : null,
          w.body ? h('details.ai-fold', { open: true }, h('summary.small', t('p.execBody', { format: w.body_format || 'text' })), h('pre.ai-pre', w.body)) : null,
          w.if_match ? h('div.small.muted', t('p.execIfMatch', { etag: w.if_match })) : null,
          outcome, ask,
          w.result ? h('details.ai-fold', h('summary.small', t('p.result'), ' · ', h('code.small', excerpt(w.result, 160))), h('pre.ai-pre', w.result)) : null),
        pending ? writeDecision(w) : null);
    }
    // writeDecision is a write's Apply and Cancel: Apply confirms it at the revision and ETag it was shown at, Cancel
    // cancels it, and both redraw the conversation. / writeDecision 是写入的“应用/取消”：应用按所见的修订号与 ETag 确认，
    // 取消则取消，之后都重绘对话。
    function writeDecision(w) {
      var done = function (res) {
        var b = res.body || {};
        if (res.status !== 200) UI.toast(b.error || String(res.status), res.status === 412 ? '' : 'error');
        reloadConversation();
      };
      var apply = h('button.btn.btn--primary.btn--sm', { type: 'button', disabled: !w.valid, onclick: function () {
        apply.disabled = cancel.disabled = true;
        decideWrite(w, 'confirm').then(done, function (e) { apply.disabled = cancel.disabled = false; UI.fail(e); });
      } }, UI.icon('check'), t('p.writeApply'));
      var cancel = h('button.btn.btn--ghost.btn--sm', { type: 'button', onclick: function () {
        apply.disabled = cancel.disabled = true;
        decideWrite(w, 'cancel').then(done, function (e) { apply.disabled = cancel.disabled = false; UI.fail(e); });
      } }, t('p.writeCancel'));
      return h('div.btn-row', apply, cancel);
    }
    // reloadConversation redraws the conversation from the server, as after a write is decided. / 写入决定后从服务器重绘对话。
    function reloadConversation() {
      if (!st.conv) return;
      if (st.streaming) { setTimeout(reloadConversation, 300); return; }
      UI.api('GET', '/api/conversations/' + encodeURIComponent(st.conv)).then(function (c) {
        drawConversation(c);
        refreshProposal();
      }, UI.fail);
    }
    function drawConversation(c) {
      UI.clear(log);
      st.convSkill = c.skill || '';
      setSkill(st.convSkill);
      var T = null, msgs = c.messages || [];
      msgs.forEach(function (m, i) {
        if (c.folded && i === c.folded) log.appendChild(h('div.ai-divider.small.muted', t('p.summarized')));
        if (m.role === 'user') { T = null; userMsg(m.content); return; }
        if (!T) T = turn();
        if (m.role === 'assistant') {
          if (m.content) { T.text(m.content); T.flush(); }
          (m.tool_calls || []).forEach(function (tc) { T.tool(tc.id, tc.name, tc.arguments); });
          if (m.stopped) T.note(t('p.stopped'));
          if (m.error) T.note(m.error, 'danger');
        } else if (m.role === 'tool') {
          if (m.tool_name === 'ask_user' && !m.is_error) T.note(t('p.chose', { choice: m.content }));
          T.result(m.tool_call_id, m.tool_name, m.content, m.is_error, m.cut);
        }
      });
      if (c.write) { if (!T) T = turn(); T.write(c.write); }
      if (c.ask) { if (!T) T = turn(); T.ask(c.ask, true); }
      st.last = T;
      var lastMsg = msgs[msgs.length - 1];
      if (T && !c.ask && !c.write && !c.busy && lastMsg && (lastMsg.role !== 'user')) T.retry();
      else if (lastMsg && lastMsg.role === 'user' && !c.busy) { T = turn(); st.last = T; T.retry(); }
      scrollDown(true);
    }

    // ---- Chatting / 对话 ----
    function setBusy(on) {
      st.streaming = on;
      UI.mount(sendBtn, UI.icon(on ? 'stop' : 'send'), on ? t('p.stop') : t('p.send'));
      sendBtn.classList.toggle('btn--danger', on);
      // The proposal waits while the answer may still change it. / 回答进行中提案可能还会变，暂不可操作。
      propBox.classList.toggle('is-busy', on);
      pick.disabled = on;
      input.disabled = false;
    }
    // page is the context sent with a message: the page shown, and the text selected on it (not in the panel).
    // page 是随消息发送的上下文：当前页面及其上选中的文字（不含面板内的）。
    function page() {
      if (!st.sendPage || !window.WB || !WB.page) return undefined;
      var p = WB.page(), sel = '';
      try {
        var s = window.getSelection();
        if (s && s.rangeCount && !box.contains(s.anchorNode)) sel = String(s).slice(0, 4000);
      } catch (e) { /* none / 无 */ }
      if (!sel && st.picked) sel = st.picked;
      return { module: p.module, page: p.page, title: p.title, selection: p.selection || undefined, text: sel || undefined,
        editable: p.editable || undefined };
    }
    // pageCall runs a page tool's call on the page shown and sends its answer back; the chat waits for it.
    // pageCall 在当前页面上执行页面工具的调用并回传其应答；对话会等待它。
    function pageCall(T, ev) {
      var conv = st.conv;
      T.onPage(ev.id);
      var run = window.WB && WB.pageTool ? WB.pageTool(ev.name, ev.arguments || {}) : Promise.reject(new Error('the workbench has no page tools'));
      run.then(function (res) {
        if (ev.name === 'page_edit' && res && res.drafted) T.note(t('p.drafted'), 'ok');
        if (ev.name === 'page_revert' && res && res.reverted) T.note(t('p.reverted'));
        if (ev.name === 'page_fill' && res && res.filled && res.filled.length) T.note(t('p.filled', { n: res.filled.length }), 'ok');
        return { conversation: conv, id: ev.id, result: res == null ? {} : res };
      }, function (e) {
        return { conversation: conv, id: ev.id, error: (e && e.message) || String(e) };
      }).then(function (body) {
        return UI.api('POST', '/api/chat/page', body);
      }).catch(function () { /* the chat's own timeout ends the wait / 由对话自身的超时结束等待 */ });
    }
    function submit() {
      var msg = input.value.trim();
      if (!msg || st.streaming) return;
      // /name, an enabled skill's, picks it; the rest is the message, and nothing is sent without one.
      // /name（某个已启用技能）选择该技能；其余部分为消息，没有消息则不发送。
      var m = msg.match(/^\/([a-z0-9-]+)(?:\s+([\s\S]*))?$/);
      if (m && skillOf(m[1])) {
        setSkill(m[1]);
        msg = (m[2] || '').trim();
        hidePicker();
        if (!msg) { input.value = ''; return; }
      }
      if (!st.conv) UI.clear(log);
      input.value = '';
      log.querySelectorAll('.ai-retry').forEach(function (r) { r.remove(); });
      userMsg(msg);
      scrollDown(true);
      var sentPicked = st.picked;
      var body = { conversation: st.conv || undefined, message: msg };
      if (st.skill !== st.convSkill || st.inputs) {
        body.skill = st.skill;
        if (st.skill && st.inputs) body.inputs = st.inputs;
      }
      run(body);
      if (sentPicked) setPicked('');
    }
    function answer(id, choice) {
      if (st.streaming) return;
      run({ conversation: st.conv, answer: { id: id, choice: choice } });
    }
    function retry(T) {
      if (st.streaming || !st.conv) return;
      if (T && T.el) T.el.remove();
      run({ conversation: st.conv, retry: true });
    }
    function stop() {
      if (st.conv) UI.api('POST', '/api/chat/stop', { conversation: st.conv }).catch(function () { /* the abort ends it / 中止即结束 */ });
      if (st.ctrl) st.ctrl.abort();
    }
    function run(body) {
      body.page = page();
      body.lang = UI.lang();
      var T = turn();
      st.last = T;
      T.working('p.st.wait');
      st.ctrl = typeof AbortController !== 'undefined' ? new AbortController() : null;
      setBusy(true);
      var fresh = !body.conversation;
      UI.stream('/api/chat', body, function (ev) {
        switch (ev.type) {
          case 'start':
            st.conv = ev.conversation; save(CONV_KEY, st.conv);
            st.convSkill = ev.skill || '';
            setSkill(st.convSkill);
            if (fresh) { st.convs.unshift({ id: ev.conversation, title: ev.title }); drawPick(); }
            break;
          case 'text': T.text(ev.text); break;
          case 'thinking': T.think(ev.text); break;
          case 'tool_call': T.tool(ev.id, ev.name, ev.arguments); break;
          case 'tool_result': T.result(ev.id, ev.name, ev.content, ev.error, ev.cut); break;
          case 'page_call': pageCall(T, ev); break;
          case 'ask': T.ask(ev, true); break;
          case 'confirm': T.write(ev.write); break;
          case 'usage': footer(ev.today); break;
          case 'summary': T.note(t('p.summary')); break;
          case 'proposal': T.note(t('p.step', { tool: t('tool.' + ev.name), summary: ev.text || '' })); break;
          case 'skill': st.convSkill = ev.skill; setSkill(ev.skill); T.note(t('p.skillLoaded', { skill: skillTitle(ev.skill) })); break;
        }
      }, { signal: st.ctrl ? st.ctrl.signal : undefined }).then(function (end) {
        T.idle();
        T.flush();
        var why = end && end.reason;
        if (why === 'stopped') T.note(t('p.stopped'));
        else if (why === 'max_tool_calls' || why === 'max_tokens_per_day') T.note(t('p.limit.' + why), 'warn');
        if (why !== 'ask' && why !== 'confirm') T.retry();
      }, function (e) {
        T.idle();
        T.flush();
        if (e && e.name === 'AbortError') T.note(t('p.stopped'));
        else T.note(e && e.message ? e.message : String(e), 'danger');
        if (st.conv) T.retry();
      }).then(function () {
        setBusy(false);
        st.ctrl = null;
        list();
        refreshProposal();
        scrollDown();
      });
    }
    // welcome is a new conversation's first screen: what the assistant may do at the user's level, a few questions
    // about the page shown, and the keys. / 新对话的首屏：按用户级别说明助手能做什么，给出几个与当前页面相关的问题，以及快捷键。
    function welcome() {
      var lv = (st.info && st.info.level) || 'read', order = ['read', 'edit', 'propose', 'apply', 'write'], n = Math.max(0, order.indexOf(lv));
      var can = order.slice(0, n + 1).map(function (k) { return h('li', UI.icon(k === 'read' ? 'search' : k === 'edit' ? 'edit' : k === 'propose' ? 'layers' : k === 'write' ? 'save' : 'check'), h('span', t('p.can.' + k))); });
      var mod = (window.WB && WB.page ? WB.page().module : '') || '';
      var picks = suggestions(mod);
      if (st.picked) picks.unshift('sg.sel');
      UI.mount(log, h('div.ai-welcome',
        h('div.ai-welcome__icon', UI.icon('sparkle')), h('h3', t('p.hello')), h('ul.ai-can', can),
        h('div.ai-try', h('div.ai-try__label', t('p.try')), picks.slice(0, 4).map(function (k) {
          return h('button.ai-suggest', { type: 'button', onclick: function () { input.value = t(k); submit(); } }, UI.icon('chev'), h('span', t(k)));
        })),
        h('div.ai-tips', t('p.tips', { key: KEY }))));
    }
    function suggestions(mod) {
      var by = [['gw.overview', ['sg.health']], ['gw.listeners', ['sg.engine']], ['gw.reverse', ['sg.route']], ['gw.tls', ['sg.tls']],
        ['sys.config', ['sg.config']], ['sys.json', ['sg.config']], ['sys.check', ['sg.config']], ['sys.logs', ['sg.errors']], ['cluster', ['sg.cluster']],
        ['gw.medialib', ['sg.media']], ['bittorrent', ['sg.bt']], ['sync', ['sg.sync']], ['gw.webdav', ['sg.webdav']]];
      var out = [];
      by.forEach(function (x) { if (mod === x[0]) out = out.concat(x[1]); });
      ['sg.page', 'sg.health', 'sg.errors', 'sg.config'].forEach(function (k) { if (out.indexOf(k) < 0) out.push(k); });
      return out;
    }

    // The text selected on the page: kept for the next message, and a small Ask AI button beside it.
    // 页面上选中的文字：保留给下一条消息，并在其旁显示一个小的“问 AI”按钮。
    var askBtn = h('button.ai-selask', { type: 'button', hidden: true, onmousedown: function (e) { e.preventDefault(); }, onclick: function () {
      var text = String(window.getSelection() || '').trim() || st.pickedNow || '';
      hideAsk();
      if (!st.open) toggle();
      setPicked(text);
      if (!input.value.trim()) input.value = t('sg.sel');
      input.focus(); input.select();
    } }, UI.icon('sparkle'), t('p.askSel'));
    document.body.appendChild(askBtn);
    function hideAsk() { askBtn.hidden = true; }
    function onSelect() {
      var sel = window.getSelection(), text = sel ? String(sel).trim() : '';
      if (!text || text.length < 2 || !sel.rangeCount || box.contains(sel.anchorNode) || !shell.contains(sel.anchorNode) || !document.body.contains(shell)) { hideAsk(); return; }
      var a = sel.anchorNode && (sel.anchorNode.nodeType === 1 ? sel.anchorNode : sel.anchorNode.parentElement);
      if (!a || !a.closest('.content') || a.closest('input, textarea, select, [contenteditable]')) { hideAsk(); return; }
      st.pickedNow = text.slice(0, 4000);
      if (st.open) setPicked(st.pickedNow);
      var r = sel.getRangeAt(0).getBoundingClientRect();
      askBtn.hidden = false;
      askBtn.style.top = Math.min(window.innerHeight - 40, r.bottom + 8) + 'px';
      askBtn.style.left = Math.max(8, Math.min(window.innerWidth - askBtn.offsetWidth - 8, r.right - askBtn.offsetWidth)) + 'px';
    }
    document.addEventListener('mouseup', function (e) { if (askBtn.contains(e.target)) return; setTimeout(onSelect, 0); });
    document.addEventListener('keyup', function (e) { if (e.shiftKey) setTimeout(onSelect, 0); });
    window.addEventListener('scroll', hideAsk, true);
    window.addEventListener('hashchange', hideAsk);

    window.FitAI.toggle = function () { if (document.body.contains(box)) toggle(); };
    // askText opens the panel with text in its box, sent when send. It is not FitAI.ask (ai/ask.js), which every Ask AI
    // button calls with a spec. / askText 打开面板并把 text 填入输入框（send 时发送）；不覆盖各“问 AI”按钮所用的 FitAI.ask。
    window.FitAI.askText = function (text, send) {
      if (!document.body.contains(box)) return;
      if (!st.open) toggle();
      if (text) input.value = text;
      if (send && text) submit(); else input.focus();
    };
    return button;
  }

  // KEY opens and closes the panel from any page: Ctrl+J, ⌘J on a Mac. / KEY 在任何页面开关面板：Ctrl+J，Mac 上为 ⌘J。
  var MAC = /Mac|iPhone|iPad/.test(navigator.platform || '');
  var KEY = MAC ? '⌘J' : 'Ctrl J';
  var WIDTH_KEY = 'fit_ai_w';
  function loadLocal(k) { try { return localStorage.getItem(k) || ''; } catch (e) { return ''; } }
  function saveLocal(k, v) { try { localStorage.setItem(k, v); } catch (e) { /* ignore / 忽略 */ } }
  document.addEventListener('keydown', function (e) {
    if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && (e.key === 'j' || e.key === 'J') && window.FitAI && FitAI.toggle) {
      e.preventDefault();
      FitAI.toggle();
    }
  });

  // The assistant's entry above the menu: Ask AI where the console serves it, and, where it does not, what the assistant
  // is and how to turn it on, so that it is never out of sight. / 菜单上方的助手入口：控制台提供助手时为“问 AI”；未提供时说明
  // 助手是什么、如何开启，使它始终可见。
  var OFF_EXAMPLE = '"admin": {\n  "console": { ... },\n  "assistant": {\n    "providers": [\n      {"name": "claude", "kind": "anthropic", "api_key_env": "ANTHROPIC_API_KEY",\n       "models": [{"name": "claude-sonnet-5-5"}]},\n      {"name": "local", "kind": "ollama", "base_url": "http://127.0.0.1:11434", "models": [{"name": "qwen3:8b"}]}\n    ],\n    "default_model": {"provider": "claude", "model": "claude-sonnet-5-5"}\n  }\n}';
  if (window.WB && WB.frame) WB.frame(function (o) {
    var ui = UI.scope('', 'ai'), t = ui.t;
    var modules = (o.wb && o.wb.modules) || [], served = modules.indexOf('ai') >= 0;
    var ai = (o.wb && o.wb.assistant) || null;
    // The panel draws by the same state: off, there is no panel and no Ask AI buttons, only this entry and the Settings
    // page. / 面板按同一状态绘制：关闭时没有面板与“问 AI”按钮，只有此入口与设置页。
    if (window.FitAI) FitAI.state = ai;
    if (served && (!ai || (ai.enabled && ai.level !== 'off'))) {
      return { side: h('button.ai-side', { type: 'button', title: t('p.shortcut', { key: KEY }), onclick: function () { if (FitAI.toggle) FitAI.toggle(); } },
        h('span.ai-side__icon', UI.icon('sparkle')), h('span.ai-side__label', t('p.launch')), h('kbd', KEY)) };
    }
    // On, but off for this user: no entry, as before. / 已开启但对本用户为 off：没有入口，与以前相同。
    if (served && ai && ai.enabled) return null;
    if (o.target) return null;
    if (served) {
      // Off: the way to turn it on is the Settings page, not the config file. / 关闭时：开启入口是设置页，而不是配置文件。
      return { side: h('button.ai-side.ai-side--off', { type: 'button', onclick: function () {
        UI.modal({ title: t('off.title'), wide: true, body: h('div.stack', h('p', t('off.what')), h('p', t('off.now'))),
          actions: [{ label: t('off.settings'), kind: 'primary', onclick: function () { location.hash = '#/ai/settings'; return false; } }] });
      } }, h('span.ai-side__icon', UI.icon('sparkle')), h('span.ai-side__label', t('off.side')), h('span.badge', t('off.badge'))) };
    }
    return { side: h('button.ai-side.ai-side--off', { type: 'button', onclick: function () {
      UI.modal({ title: t('off.title'), wide: true, body: h('div.stack',
        h('p', t('off.what')), h('p', t('off.how')), h('pre.cf-pre', OFF_EXAMPLE)),
        actions: [{ label: t('off.copy'), onclick: function () { UI.copy(OFF_EXAMPLE); return false; } },
          { label: t('off.docs'), kind: 'primary', onclick: function () { window.open('https://github.com/lesismal/fit/blob/main/docs/console.md#the-assistant', '_blank', 'noopener'); } }] });
    } }, h('span.ai-side__icon', UI.icon('sparkle')), h('span.ai-side__label', t('off.side')), h('span.badge', t('off.badge'))) };
  });

  window.FitAI = window.FitAI || {};
  window.FitAI.panel = panel;
  window.FitAI.markdown = markdown;
})();
