// The assistant's Functions page: every tool of the registry (GET /api/tools), by group, with the level a user needs
// for it, whether this user may call it under the settings in use and why not, what it does, and the JSON Schema of
// its arguments. The model is told what a tool does in English; the page says it in the workbench's language.
//
// 助手的功能页：注册表中的每个工具（GET /api/tools），按组列出：所需级别、当前设置下本用户能否调用及原因、作用说明，以及参数
// 的 JSON Schema。工具说明以英文提供给模型；本页以工作台的语言显示。
(function () {
  'use strict';

  // [key, en, zh]: the page's words, and each tool's description. / 页面的词条，以及每个工具的说明。
  var WORDS = [
    ['fn.title', 'Functions', '功能'], ['fn.level', 'Your level: {level}', '你的级别：{level}'],
    ['fn.model', 'Model: {model}', '模型：{model}'], ['fn.noModel', 'No model is set yet.', '尚未设置模型。'],
    ['fn.useTools', 'calls tools', '调用工具'], ['fn.noTools', 'calls no tools', '不调用工具'],
    ['fn.note', 'The tools the assistant may call. Each reads what this fit runs, on the console\'s pool, through the Admin API in process; secrets are redacted from every result, and each result is bounded. A read tool writes nothing. The page tools draft into the open page, which you save yourself with its Save and apply bar, or with page_save when the assistant is asked to save the draft; the propose tools only add steps to a proposal, which a person whose level is apply or write applies after a second confirm; config_write saves a checked change as one new version, and proposal_apply applies a pending proposal; both wait for your confirmation in the panel before anything is saved or applied.',
      '助手可以调用的工具。每个工具都在控制台的线程池上、经进程内的 Admin API 读取本 fit 的运行情况；每个结果都会脱敏并受大小限制。读取工具不写入任何内容：页面工具在打开的页面上起草，由你用“保存并应用”保存，或在要求助手保存草稿时由 page_save 保存；提案工具只向提案加入步骤，由级别为 apply 或 write 的人再次确认后应用；config_write 把检查通过的变更保存为一个新版本，proposal_apply 应用待定提案；两者都会先在面板中请你确认，确认后才会保存或应用。'],
    ['fn.name', 'Tool', '工具'], ['fn.needs', 'Level', '级别'], ['fn.state', 'State', '状态'], ['fn.what', 'What it does', '作用'],
    ['fn.on', 'enabled', '已启用'], ['fn.off', 'disabled', '未启用'], ['fn.schema', 'Arguments', '参数'],
    ['g.config', 'Config', '配置'], ['g.runtime', 'Runtime', '运行时'], ['g.roles', 'Roles', '角色'], ['g.media', 'Media', '媒体'], ['g.sync', 'Sync', '数据同步'], ['g.bittorrent', 'BitTorrent', 'BitTorrent'], ['g.webdav', 'WebDAV', 'WebDAV'], ['g.admin', 'Admin API', '管理 API'], ['g.cluster', 'Cluster', '集群'], ['g.logs', 'Logs', '日志'],
    ['g.page', 'Page', '页面'], ['g.change', 'Change', '变更'], ['g.convert', 'Convert', '转换'], ['g.agent', 'Agent', '代理'],
    ['why.data.send_logs is off', 'off: data.send_logs is not set', '未启用：未设置 data.send_logs'],
    ['why.data.send_access_log is off', 'off: data.send_access_log is not set', '未启用：未设置 data.send_access_log'],
    ['why.the model does not call tools', 'the model calls no tools', '该模型不调用工具'],
    ['t.config_get', 'Reads the base or the effective config, whole or by top-level members, as JSON, .conf or YAML, redacted.', '读取基础配置或生效配置（整体或按顶层成员），格式为 JSON、.conf 或 YAML，已脱敏。'],
    ['t.schema_describe', 'Describes a member of the config from its schema: type, values, default and members, in English or Chinese.', '根据 schema 描述配置的某个成员：类型、取值、默认值与子成员，英文或中文。'],
    ['t.config_validate', 'Checks config text, or a patch over the running config, as fit validate does, with each error\'s line and column.', '像 fit validate 一样检查配置文本或基于运行配置的补丁，给出每个错误的行与列。'],
    ['t.versions_diff', 'Lists the kept versions, and what changed between two of them.', '列出保存的版本，以及两个版本之间的变化。'],
    ['t.config_sources', 'Where the effective config\'s members and elements came from: the base (file, store, admin, console or cluster) or a provider (Docker, Consul, Consul KV, etcd or Kubernetes), in what order they win, and what a provider provided that the config shadowed.',
      '生效配置的各成员与元素来自哪里：基础配置（文件、store、admin、控制台或集群）或某个提供方（Docker、Consul、Consul KV、etcd 或 Kubernetes）、它们的优先顺序，以及提供方提供但被配置遮挡的部分。'],
    ['t.status_get', 'What runs now: version, listeners, connections, upstreams, roles, engine limits and uptime.', '当前运行情况：版本、监听器、连接、上游、角色、引擎限制与运行时长。'],
    ['t.metrics_query', 'The metrics as they stand, filtered by name, route, upstream or listener.', '当前指标，可按名称、路由、上游或监听器筛选。'],
    ['t.upstream_health', 'Each upstream pool\'s backends: up or down, in flight, succeeded and failed.', '每个上游池的后端：是否可用、进行中、成功与失败数。'],
    ['t.consistency_check', 'The differences between what runs and the config, as the Consistency page shows them.', '运行状态与配置之间的差异，与一致性页面相同。'],
    ['t.certs_list', 'The certificates served: names, source (all TLS listeners or a listener, ACME or on-demand), issuer, validity and days left, key type and fingerprint, with the ACME settings: the CA\'s directory, the account\'s email and whether an external account binding is set.', '提供的证书：名称、来源（全部 TLS 监听或某个监听、ACME 或按需）、签发者、有效期与剩余天数、密钥类型与指纹，以及 ACME 设置：CA 的 directory、账户邮箱与是否设置了 external account binding。'],
    ['t.cache_zones', 'The cache\'s zones, their sizes and hit rates.', '缓存区、大小与命中率。'],
    ['t.log_tail', 'The latest lines of fit\'s own log, from a bounded ring in memory, by logger, level and text.', 'fit 自身日志的最新行（来自内存中的有界环形缓冲），可按记录器、级别与文字筛选。'],
    ['t.access_log_sample', 'Recent lines of the access log\'s file matching a route, status, client or text.', '访问日志文件中与路由、状态码、客户端或文字匹配的最近行。'],
    ['t.adapt_convert', 'Converts nginx or Caddyfile text to fit\'s config, as fit adapt does, with what it could not convert.', '像 fit adapt 一样把 nginx 或 Caddyfile 文本转换为 fit 配置，并列出无法转换的部分。'],
    ['t.ask_user', 'Asks you a question with options, shown as buttons in the panel; your choice is the result.', '向你提出带选项的问题（在面板中显示为按钮），你的选择即为结果。'],
    ['t.skill_load', 'Loads an enabled skill the assistant picked from the catalog: its whole prompt, and from then on only the tools it names that your level allows.',
      '加载助手从目录中选出的已启用技能：其完整提示词；此后只使用它所列且你的级别允许的工具。'],
    ['why.needs the level propose', 'needs the level propose', '需要 propose 级别'],
    ['why.needs the level edit', 'needs the level edit', '需要 edit 级别'],
    ['why.needs the level write', 'needs the level write', '需要 write 级别'],
    ['t.page_get', 'Reads what the open page holds, your unsaved edits included: the members it edits as its draft has them, redacted. Runs in the page.',
      '读取当前打开页面的内容（含你未保存的修改）：其所编辑成员在草稿中的值，已脱敏。在页面中执行。'],
    ['t.page_edit', 'Drafts the change you asked for into the open page\'s form or text tab, marked as the assistant\'s and unsaved. Never submits or saves: Save and apply stays your click.',
      '把你要求的修改起草到当前页面的表单或文本标签页中，标为助手所写且未保存。从不提交或保存：“保存并应用”始终由你点击。'],
    ['t.page_revert', 'Takes the assistant\'s drafts off the open page, back to what it held before them.', '从当前页面撤回助手的草稿，恢复到起草之前的内容。'],
    ['t.page_fill', 'Fills in the form the open page or dialog shows, as you would: types into fields, ticks checkboxes, picks options, and marks them. Never a secret field, never submits: you click Save, review the changes and confirm.',
      '像你一样填写当前页面或对话框中的表单：在字段中输入、勾选复选框、选择选项，并标出所填内容。从不填写机密字段，也从不提交：由你点“保存”、审核变更并确认。'],
    ['t.config_propose', 'Adds a config change to the conversation\'s proposal: top-level members, or operations at JSON pointers; checked as a whole, never applied by the assistant.',
      '向对话的提案加入一项配置变更：顶层成员，或按 JSON 指针的操作；整体检查，助手从不自行应用。'],
    ['t.config_write', 'Saves a change to the config as one new version: top-level members, or operations at JSON pointers, checked as fit validate does and with a dry run; it always waits for your confirmation on the card before it saves, and then reports the new version and its warnings.',
      '把配置变更保存为一个新版本：顶层成员，或按 JSON 指针的操作，像 fit validate 一样检查并试运行；保存前一律先在确认卡上请你确认，确认后保存并报告新版本与警告。'],
    ['t.proposal_apply', 'Applies the conversation\'s pending proposal as the panel\'s Apply does: its config change as one new version, then its cache purges and its media, BitTorrent and WebDAV steps; it always waits for your confirmation on the card before it applies, and then reports the version and each step\'s result.',
      '像面板的“应用”一样应用对话中待定的提案：配置变更作为一个新版本，随后执行缓存清除以及媒体、BitTorrent 与 WebDAV 步骤；应用前一律先在确认卡上请你确认，确认后应用并报告版本与各步骤结果。'],
    ['t.page_save', 'Saves the draft the open page holds through its own Save and apply: the page lists its changes and asks you to confirm before it saves, and then reports the new version and warnings, or the page\'s errors. Nothing is saved without a page or with no unsaved changes.',
      '通过页面自己的“保存并应用”保存当前页面的草稿：页面会列出变更，保存前请你确认，然后报告新版本与警告，或页面错误。没有页面或没有未保存的改动时不保存。'],
    ['t.reconcile_propose', 'Adds Consistency fixes to the proposal, by difference and action; applied together through the reconcile endpoint.', '向提案加入一致性修复（按差异与操作）；经 reconcile 接口一起应用。'],
    ['t.rollback_propose', 'Proposes applying a kept version again, as a new version.', '提议将保存的某个版本重新应用为新版本。'],
    ['t.cache_purge_propose', 'Adds a cache purge, by zone, URL, tag or all, run after the proposal\'s config change.', '加入一次缓存清除（按缓存区、URL、标签或全部），在提案的配置变更之后执行。'],
    ['t.media_library_search', 'The media libraries, or one library\'s items searched and filtered by codec, resolution and probe errors, paged.', '列出媒体库，或按编码、分辨率与探测错误搜索、过滤某个库的条目（分页）。'],
    ['t.media_item_get', 'An item\'s tracks, codecs, renditions, subtitles, sidecar and probe errors, and what uses it now.', '条目的轨道、编码、码率版本、字幕、sidecar 与探测错误，以及当前使用它的频道与会话。'],
    ['t.channels_status', 'Each channel\'s now and next with the position, and its push targets\' state, bytes and last error; never a stream key.', '各频道正在与即将播放的条目及进度，以及推流目标的状态、字节数与最近错误；从不含推流密钥。'],
    ['t.playback_sessions', 'Playback sessions by resource and address, each subject\'s against max_sessions, and the 403s by reason; subjects hashed unless data.send_subjects.', '按资源与地址列出播放会话、各主体相对 max_sessions 的数量与按原因统计的 403；除非设置 data.send_subjects，主体以哈希显示。'],
    ['t.media_scan_propose', 'Adds a rescan of a library to the proposal.', '向提案加入一次媒体库重新扫描。'],
    ['t.media_session_end_propose', 'Adds the end of playback sessions to the proposal, by subject and session.', '向提案加入结束播放会话（按主体与会话）。'],
    ['t.media_key_rotate_propose', 'Adds the rotation of a media_auth key, or all, to the proposal; the new secret is never shown.', '向提案加入 media_auth 某个或全部密钥的轮换；新密钥从不显示。'],
    ['t.media_file_propose', 'Adds a rename, move, delete or sidecar edit of a library\'s files to the proposal, with what plays them now.', '向提案加入媒体库文件的重命名、移动、删除或 sidecar 编辑，并附上当前播放它们的频道与观众。'],
    ['t.sync_pipelines', 'The sync pipelines\' state, counts, throughput, lag and last error; one pipeline\'s whole status and its config.', '各同步管道的状态、计数、吞吐、延迟与最近的错误；或单个管道的完整状态及其配置。'],
    ['t.sync_test', 'Tests a running pipeline\'s source and sink connections, writing no record.', '测试运行中管道的源与 sink 连接，不写入任何记录。'],
    ['t.sync_dry_run', 'Reads a pipeline\'s first records through its transforms, writing nothing; values as their kinds unless data.send_records.', '读取管道的前几条记录并经过各转换，不写入任何内容；除非设置 data.send_records，值只显示其类型。'],
    ['t.sync_dead_letters', 'A pipeline\'s dead letters: error, where it failed and attempts; values as their kinds unless data.send_records.', '管道的死信：错误、失败位置与尝试次数；除非设置 data.send_records，值只显示其类型。'],
    ['t.bt_torrents', 'The BitTorrent client\'s torrents: state, why held, progress, rates, peers, ratio and time left; by state, category or name.', 'BitTorrent 客户端的种子：状态、被保持的原因、进度、速率、peer、分享率与剩余时间；可按状态、分类或名称筛选。'],
    ['t.bt_torrent', 'One torrent whole: its status, files with priorities, peers, trackers with their announces, peer sources and web seeds; never a passkey.', '单个种子的完整信息：状态、文件及优先级、peer、tracker 及其 announce 状态、peer 来源与 Web 种子；从不含 passkey。'],
    ['t.bt_rss', 'The RSS auto-download: each feed\'s last poll and result, the rules and what they added, the latest items seen; a feed\'s URL without its passkey.', 'RSS 自动下载：各订阅源的上次轮询与结果、各规则及其添加的种子、最近见过的条目；订阅源 URL 不含 passkey。'],
    ['t.bt_tracker_stats', 'The tracker\'s totals, refusals by reason and the allow-list\'s swarms; never a passkey.', 'tracker 的总计、按原因统计的拒绝与白名单中种子的 swarm；从不含 passkey。'],
    ['t.webdav_shares', 'The directories served over WebDAV now: their roots, how the locks are kept, the locks held against their bound, requests by method, bytes up and down, uploads ok and failed, and the 503s of a busy disk.',
      '当前通过 WebDAV 提供的目录：根目录、锁的存放方式、已持有的锁与上限、按方法的请求数、上下行字节数、成功与失败的上传，以及磁盘繁忙导致的 503。'],
    ['t.webdav_locks', 'The locks WebDAV clients hold: root, path, id, depth, scope, the user and owner, and when each ends; a page of them, by share.',
      'WebDAV 客户端持有的锁：根目录、路径、ID、深度、类型、用户与持有者，以及到期时间；可按共享分页。'],
    ['t.webdav_unlock_propose', 'Adds the removal of WebDAV locks, by id, to the proposal, for a client that crashed and left one behind.', '向提案加入移除 WebDAV 锁（按 ID），用于崩溃客户端遗留的锁。'],
    ['t.admin_api', 'The Admin API\'s listener (address, bound address, TLS, whether a token is required) and its encrypted tunnel: on or off, its addresses, certificate source, self-signed fingerprint, client CA, connection limit, where its settings come from and its error.',
      'Admin API 的监听（地址、实际绑定地址、TLS、是否要求令牌）及其加密隧道：开关、地址、证书来源、自签名指纹、客户端 CA、连接上限、设置来源与错误。'],
    ['t.admin_tokens', 'The Admin API\'s tokens: name, id, creation, expiry and last use, and whether a store keeps them; never a token itself.',
      'Admin API 的令牌：名称、ID、创建与过期时间、最近使用，以及是否由 store 保存；从不包含令牌本身。'],
    ['t.admin_exec', 'Calls fit\'s Admin API in process with one request — its method, path, query and body — and returns the status the API answered, the body redacted and cut, and its ETag. A GET changes nothing and runs at once; any other method waits for your Apply on the card, and runs once. It is refused for the paths that issue or revoke tokens, change the API\'s own listener or tunnel, import or export a whole config, or change a manager\'s records, and it never reaches the console\'s own API. Read with the read tools what one of them reads; call it for what none of them does, as a reload or a dry run. On a manager, member runs the request on that member\'s Admin API instead: a GET needs a viewer of the member, any other method its admin, and a write only while the manager can write its members and the member runs this manager\'s version.',
      '以一条请求在进程内调用 fit 的管理 API——方法、路径、查询与请求体——返回其应答的状态码、脱敏并截断的内容与 ETag。GET 不做改动、立即执行；其他方法会等待你在确认卡上点“应用”，且只执行一次。签发或吊销令牌、修改管理 API 自身的监听或隧道、导入或导出整份配置、修改管理端对节点的记录等路径会被拒绝，且从不访问控制台自身的 API。专用工具能读的先用专用工具；它们都做不到的才调用它，例如重载或试运行。在管理端上，member 让请求改在成员的 Admin API 上执行：GET 需要该成员上的查看者角色，其他方法需要其管理员角色；写入还要求管理端可写其成员、成员运行与本管理端相同的版本。'],
    ['t.bt_add_propose', 'Adds a torrent by magnet link or .torrent URL to the proposal, in a category, paused or sequential.', '向提案加入按磁力链接或 .torrent URL 添加种子，可指定分类、暂停或顺序下载。'],
    ['t.bt_pause_propose', 'Adds the pause of torrents, by ID, to the proposal.', '向提案加入暂停种子（按 ID）。'],
    ['t.bt_resume_propose', 'Adds the resume of paused torrents, by ID, to the proposal.', '向提案加入恢复已暂停的种子（按 ID）。'],
    ['t.cluster_members', 'This manager\'s members as last polled: health, versions, config version, drift, sync, certificates, alerts; by group, label or status.',
      '本管理端成员的最近轮询状态：健康、版本、配置版本、漂移、同步、证书与告警；可按分组、标签或状态筛选。'],
    ['t.cluster_templates', 'The templates, their parts, variables and groups, and each member\'s sync with them.', '模板及其拥有的部分、变量与分组，以及各成员与模板的同步状态。'],
    ['t.cluster_rollouts', 'Rollouts planned, running and past, batch by batch with each member\'s result, and the latest operations.', '已规划、进行中与过去的发布（逐批及各成员结果），以及最近的操作。'],
    ['t.cluster_metrics', 'Each member\'s requests, connections, reloads and backends down, read now, and their sums by group; a slow or down member is reported, not waited for.',
      '各成员当前读取的请求、连接、重载与不可用后端，以及按分组的汇总；慢或离线的成员只报告、不等待。'],
    ['t.cluster_certs', 'The certificate inventory across the members, as polled, the one that expires first first.', '各成员证书清单（按轮询读取），最先过期的在前。'],
    ['t.cluster_bittorrent', 'The members\' BitTorrent roles, read now: torrents by state, rates, bytes, peers, publish entries and trackers, their sums, and the latest distributions with each target\'s progress.', '成员的 BitTorrent 角色（即时读取）：按状态统计的种子、速率、字节数、对端、发布条目与 tracker、合计，以及最近的分发及各目标的进度。'],
    ['t.cluster_log_tail', 'The latest lines of up to 16 members\' own logs, merged by time; a slow or down member is reported, not waited for.', '最多 16 个成员自身日志的最新行，按时间合并；慢或离线的成员只报告、不等待。'],
    ['t.rollout_propose', 'Plans a change across members as a rollout (a template\'s draft, a sync, a patch or a copy): each member\'s diff and dry run; a person starts it on the Rollouts page.',
      '把跨成员的修改规划为一次发布（模板草稿、同步、修改或复制）：各成员的差异与试运行；由人在发布页启动。'],
    ['t.cluster_op_propose', 'Checks an operation on many members (reload, rollback, check, purge, test) without starting it, and links the operations page filled in.',
      '检查对多个成员的操作（重载、回滚、检查、清除缓存、测试）但不启动，并链接到预填的操作页。'],
    ['t.drift_fix_propose', 'Plans the fix of members\' drift: a sync rollout, or a reload for a consistency difference; started by a person.',
      '规划成员漂移的修复：同步发布，或针对一致性差异的重载；由人启动。']
  ];
  var en = {}, zh = {};
  WORDS.forEach(function (w) { en[w[0]] = w[1]; zh[w[0]] = w[2]; });
  UI.addI18n({ 'en': en, 'zh-CN': zh }, 'ai');

  // functionsPage draws the page into the shell sh. / 在外框 sh 中绘制本页。
  function functionsPage(UI, sh) {
    var h = UI.h, t = UI.t;
    var el = sh.page('functions', t('fn.title'));
    sh.tools.appendChild(UI.btn('', 'refresh', function () { functionsPage(UI, sh); }, 'ghost icon'));
    UI.api('GET', '/api/tools').then(function (b) {
      var level = t('lv.' + b.level);
      var model = b.model ? t('fn.model', { model: b.provider + ' / ' + b.model }) + ' (' + (b.use_tools ? t('fn.useTools') : t('fn.noTools')) + ')' : t('fn.noModel');
      var groups = [], by = {};
      (b.tools || []).forEach(function (x) {
        if (!by[x.group]) { by[x.group] = []; groups.push(x.group); }
        by[x.group].push(x);
      });
      var desc = function (x) { var k = 't.' + x.name, w = t(k); return w === k ? x.description : w; };
      var why = function (x) { var k = 'why.' + x.why, w = t(k); return w === k ? x.why : w; };
      UI.mount(el,
        h('div.callout', UI.icon('info'), ' ', t('fn.note')),
        h('div.row', UI.badge(t('fn.level', { level: level }), b.level === 'off' ? 'danger' : 'ok', true), h('span.small.muted', model)),
        groups.map(function (g) {
          return UI.card(t('g.' + g), UI.table([
            { label: t('fn.name'), render: function (x) { return h('code', x.name); } },
            { label: t('fn.needs'), render: function (x) { return UI.badge(t('lv.' + x.level)); } },
            { label: t('fn.state'), render: function (x) { return x.enabled ? UI.badge(t('fn.on'), 'ok', true) : h('span', UI.badge(t('fn.off'), '', true), x.why ? h('div.small.muted', why(x)) : null); } },
            { label: t('fn.what'), render: function (x) { return h('span', desc(x)); } },
            { label: t('fn.schema'), render: function (x) {
              return h('details.ai-fold', h('summary.small', t('fn.schema')), h('pre.ai-pre', JSON.stringify(x.parameters, null, 2)));
            } }
          ], by[g]), null, true);
        }));
    }, function (e) { UI.mount(el, h('div.callout.callout--danger', e.message)); });
  }

  window.FitAI = window.FitAI || {};
  window.FitAI.functionsPage = functionsPage;
})();
