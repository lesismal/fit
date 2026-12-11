// The gateway's and the system's modules that edit the config (the admin server module): listeners, the reverse
// proxy (routes and upstreams), the forward proxy, layer 4 services, TLS, the cache zones, then the rest of the
// config's members, the config as JSON and the config's history. They share config.js's draft and its save bar.
// Needs ui.js, workbench.js and config.js. A route of the Routes page, and an upstream with backends down on the
// Upstreams page, have an Ask AI button (I128) that asks the skill diagnose about it.
//
// 编辑配置的网关与系统模块（admin 服务端模块）：监听、反向代理（路由与上游）、正向代理、四层代理、TLS、缓存，以及
// 配置的其余成员、JSON 形式的配置与配置历史。它们共用 config.js 的草稿与保存栏。依赖 ui.js、workbench.js 与 config.js。
// “路由”页的每条路由，以及“上游”页中有后端不可用的上游，都有“问 AI”按钮（I128），以技能 diagnose 诊断它。
(function () {
  'use strict';

  // [key, en, zh] / [键, 英文, 中文]
  var WORDS = [
    ['m.reverse', 'Reverse proxy', '反向代理'], ['m.forward', 'Forward proxy', '正向代理'],
    ['m.l4', 'L4 proxy', '四层代理'], ['m.tls', 'TLS', 'TLS 证书'], ['m.cache', 'Cache', '缓存'],
    ['m.config', 'General config', '通用配置'], ['m.json', 'JSON', 'JSON'], ['m.versions', 'Config history', '配置历史'],
    ['m.check', 'Consistency', '一致性检查'], ['m.logs', 'Logs', '日志'],
    ['s.routes', 'Routes', '路由'], ['s.upstreams', 'Upstreams', '上游'],
    ['s.services', 'Layer 4 services', '四层服务'], ['s.auto_https', 'Automatic HTTPS', '自动 HTTPS'], ['s.acme', 'ACME', 'ACME'],
    ['s.certs', 'Certificates', '证书'], ['s.zones', 'Cache zones', '缓存区'],
    ['s.cache.general', 'General', '通用'],
    ['s.cache.general.note', 'The defaults of every cache zone: how much memory a zone keeps, how long a response that names no lifetime stays fresh, and whether the least recently used responses go when a zone is full. A route\'s cache middleware may set its own max_size or default_ttl; these fill in what it leaves out.', '每个缓存区的默认值：区保留多少内存、没有自带有效期的响应保持多久，以及区满时是否淘汰最久未用的响应。路由的 cache 中间件可设置自己的 max_size 或 default_ttl；未设置时取这里的值。'],
    ['s.log', 'Log', '日志'], ['s.access_log', 'Access log', '访问日志'], ['s.telemetry', 'Telemetry', '遥测'],
    ['s.metrics', 'Metrics', '指标'], ['s.pprof', 'Profiling', '性能剖析'], ['s.limits', 'Limits', '限制'], ['s.engine', 'Engine', '引擎'],
    ['s.providers', 'Providers', '配置来源'], ['s.tunnel', 'Tunnel roles', '隧道角色'], ['s.llm', 'LLM roles', 'LLM 角色'],
    ['s.webrtc', 'WebRTC', 'WebRTC'], ['s.other', 'Other', '其他'], ['s.json', 'Config as JSON', 'JSON 配置'],
    ['s.versions', 'Config history', '配置历史'],
    // routes / 路由
    ['r.all', 'All', '全部'], ['r.add', 'Add route', '添加路由'], ['r.none', 'No routes here.', '这里还没有路由。'],
    ['r.reverse.note', 'Routes match requests and hand them to a handler: proxy passes them to an upstream, static serves files, respond answers itself. Forward proxy routes are on their own page.',
      '路由匹配请求并交给处理器：proxy 转发到上游，static 提供静态文件，respond 直接应答。正向代理路由在其单独的页面中。'],
    ['r.raw.note', 'This is the routes member of the config: every route, the forward proxy routes of the forward proxy page included, not only the ones this page shows.',
      '这是配置的 routes 成员：全部路由，也包括“正向代理”页面编辑的正向代理路由，而不只是本页显示的那些。'],
    ['fw.note', 'Routes whose handler is forward_proxy: HTTP CONNECT proxying for the clients listed (other methods are answered 405). Listeners can also serve SOCKS5 with the socks protocol.',
      '处理器为 forward_proxy 的路由：为所列客户端提供 HTTP CONNECT 代理（其他方法回 405）。监听也可以通过 socks 协议提供 SOCKS5 代理。'],
    ['fw.add', 'Add forward proxy route', '添加正向代理路由'], ['fw.none', 'No forward proxy route yet.', '还没有正向代理路由。'],
    ['fw.socks', 'Listeners serving SOCKS: {list}', '提供 SOCKS 的监听：{list}'],
    ['u.add', 'Add upstream', '添加上游'], ['sv.add', 'Add service', '添加服务'],
    ['u.up', '{up} / {all} up', '{up} / {all} 可用'], ['u.addrs', '{n} addresses', '{n} 个地址'],
    // Ask AI (I128): what is asked of the assistant / “问 AI”：向助手提的问题
    ['r.ask', 'Diagnose the route {name}: does it answer, and does it fail or run slow?', '诊断路由 {name}：它是否正常应答？是否失败或变慢？'],
    ['r.port', 'Listener {port}', '监听 {port}'],
    ['r.port.note', 'Only what serves this listener is listed below; a route that names no listeners serves every one.', '下面只列出服务该监听的内容；未写监听的路由服务于全部监听。'],
    ['r.all', 'Show every listener', '显示全部监听'],
    ['u.ask', 'The upstream {name} has {down} of {all} backends down. Why, and what should I fix?',
      '上游 {name} 的 {all} 个后端中有 {down} 个不可用。原因是什么？应该修复什么？'],
    // TLS / 证书
    ['c.note', 'Every certificate this fit serves, and every certificate from files its config holds. A listener serves its own certificates first, then those all TLS listeners share, and a client is given the first whose names match. Each change on this page is a change to the draft; Save and apply makes it serve.',
      '本 fit 正在提供的每张证书，以及配置中从文件加载的每张证书。监听先提供自己的证书，再提供所有 TLS 监听共用的，客户端会拿到第一张名称匹配的。本页的每次修改都写入草稿；保存并应用后才会生效。'],
    ['c.overview', 'Overview', '概览'],
    ['c.sum.served', 'Served now', '正在提供'],
    ['c.sum.served.sub', 'on {n} listeners', '在 {n} 个监听上'],
    ['c.sum.configured', 'Configured', '已配置'],
    ['c.sum.configured.sub', '{n} enabled · {m} disabled', '已启用 {n} · 已停用 {m}'],
    ['c.sum.expiring', 'Expiring within 14 days', '14 天内过期'],
    ['c.sum.expiring.sub', 'already expired: {n}', '已过期：{n}'],
    ['c.sum.problems', 'Problems', '问题'],
    ['c.sum.problems.sub', 'expired, or files that do not load', '已过期或文件无法加载'],
    ['c.sum.dirty', 'Changes are in the draft. Until you Save and apply, the certificates under "Served now" are still the running ones.',
      '修改在草稿中。在点击“保存并应用”之前，“正在提供”下仍是在运行的证书。'],
    ['c.sum.read', 'Read {time} · refreshed every 30 seconds', '{time} 读取 · 每 30 秒刷新'],
    ['c.sum.reading', 'Reading the running certificates…', '正在读取运行中的证书…'],
    ['c.sum.read.err', 'The running certificates could not be read: {e}', '无法读取运行中的证书：{e}'],
    ['c.sum.inspect.err', 'The certificate files could not be checked: {e}', '无法检查证书文件：{e}'],
    ['c.sum.soon', '{n} certificates expire within 14 days: {list}', '{n} 张证书将在 14 天内过期：{list}'],
    ['c.sum.expired', '{n} certificates have expired: {list}', '{n} 张证书已过期：{list}'],
    ['c.check', 'Check', '检查'],
    ['c.check.all', 'Check all files', '检查全部文件'],
    ['c.check.all.done', 'Checked {n} certificates: {bad} do not load.', '已检查 {n} 张证书：{bad} 张无法加载。'],
    ['c.check.failed', 'Does not load', '无法加载'],
    ['c.check.done', 'The certificate and key load; the key matches the certificate.', '证书与私钥可加载，且私钥与证书匹配。'],
    ['c.check.err', 'The files do not load: {e}', '文件无法加载：{e}'],
    ['c.check.checking', 'Checking the files…', '正在检查文件…'],
    ['c.check.none', 'No configured certificate to check yet.', '还没有可检查的已配置证书。'],
    ['c.served', 'Served now', '正在提供'],
    ['c.served.note', 'What the running config serves, read from the Admin API. A client is given the first certificate of the listener whose names match it; the order of the lists below is that preference.',
      '运行中的配置正在提供的证书，读取自 Admin API。客户端会拿到该监听上第一张名称匹配的证书；下面各列表的顺序就是这一优先级。'],
    ['c.served.empty', 'No listener serves a certificate now. Add one below, or let automatic HTTPS obtain them with ACME.', '目前没有监听在提供证书。请在下方添加，或让自动 HTTPS 用 ACME 获取。'],
    ['c.served.empty.filter', 'No served certificate matches this filter.', '没有符合该筛选条件的正在提供的证书。'],
    ['c.filter.all', 'All', '全部'],
    ['c.filter.soon', 'Expiring', '即将过期'],
    ['c.filter.expired', 'Expired', '已过期'],
    ['c.source', 'Source', '来源'],
    ['c.source.file.all', 'All TLS listeners', '全部 TLS 监听'],
    ['c.source.file.listener', 'Listener file', '监听文件'],
    ['c.source.on_demand', 'On-demand TLS', '按需 TLS'],
    ['c.source.none', 'Not identified', '未识别'],
    ['c.col.cert', 'Certificate', '证书'],
    ['c.col.status', 'Served', '提供状态'],
    ['c.col.valid', 'Validity', '有效期'],
    ['c.tls.port.none', 'The listener {port} has no TLS settings yet.', '监听 {port} 还没有 TLS 设置。'],
    ['c.source.acme.note', 'Obtained by ACME for {names}', '由 ACME 为 {names} 签发'],
    ['c.details', 'Details', '详情'],
    ['c.details.title', 'Certificate details', '证书详情'],
    ['c.details.listener', 'Listener', '监听'],
    ['c.details.names', 'Names', '名称'],
    ['c.details.subject', 'Subject', '主体'],
    ['c.details.issuer', 'Issuer', '签发者'],
    ['c.details.serial', 'Serial', '序列号'],
    ['c.details.valid', 'Valid from', '生效时间'],
    ['c.details.until', 'Expires', '过期时间'],
    ['c.details.days', 'Days left', '剩余天数'],
    ['c.details.key', 'Key', '密钥'],
    ['c.details.chain', 'Certificates in the file', '文件中的证书'],
    ['c.details.fingerprint', 'SHA-256 fingerprint', 'SHA-256 指纹'],
    ['c.details.copy.names', 'Copy names', '复制名称'],
    ['c.details.copy.file', 'Copy certificate file', '复制证书文件'],
    ['c.details.ask', 'Ask AI about this certificate', '就这张证书询问 AI'],
    ['c.order', 'Order', '顺序'],
    ['c.order.up', 'Move up: try this certificate earlier', '上移：更早尝试这张证书'],
    ['c.order.down', 'Move down: try this certificate later', '下移：更晚尝试这张证书'],
    ['c.order.done', 'Order changed in the draft — Save and apply.', '顺序已在草稿中修改，保存并应用后生效。'],
    ['c.order.note', 'The order is the preference: when two certificates cover a name, a client is given the first.', '顺序即优先级：两张证书都覆盖某个名称时，客户端会拿到第一张。'],
    ['c.group.all.note', 'Served by every TLS listener after its own certificates, the listeners automatic HTTPS makes included. When names overlap, the order decides which one a client gets.',
      '每个 TLS 监听在提供自己的证书之后，再提供这些证书（含自动 HTTPS 生成的监听）。名称重叠时，顺序决定客户端拿到哪一张。'],
    ['c.group.listener.note', 'This listener\'s own certificates, tried before the ones all TLS listeners share.', '该监听自己的证书，先于所有 TLS 监听共用的证书尝试。'],
    ['c.group.empty', 'No certificate from files here yet.', '这里还没有从文件加载的证书。'],
    ['c.group.none', 'No listener in the config has TLS yet; a certificate added for all TLS listeners waits for one.',
      '配置中还没有启用 TLS 的监听；添加到“全部 TLS 监听”的证书会等有监听后再提供。'],
    ['c.group.certs', '{n} configured certificates', '{n} 张已配置证书'],
    ['c.gen.title', 'Generated by automatic HTTPS', '自动 HTTPS 生成的监听'],
    ['c.gen.note', 'fit makes these from the routes\' and hosts\' names and auto_https. Ports and redirects are on the Automatic HTTPS page, the names on Routes and Hosts, and ACME\'s account on the ACME page. The HTTPS one serves its ACME certificates and the certificates added for all TLS listeners.',
      'fit 根据路由与 hosts 中的名称及 auto_https 生成这些监听。端口与重定向在“自动 HTTPS”设置，名称在“路由”与 Host 页面设置，ACME 账户在 ACME 页面设置。HTTPS 那个提供其 ACME 证书以及添加到“全部 TLS 监听”的证书。'],
    ['c.gen.https', 'HTTPS: serves its ACME certificates and the certificates of all TLS listeners.', 'HTTPS：提供其 ACME 证书与所有 TLS 监听共用的证书。'],
    ['c.gen.http', 'HTTP: redirects to HTTPS.', 'HTTP：重定向到 HTTPS。'],
    ['c.gen.for', 'Obtains certificates for', '为其获取证书：'],
    ['c.gen.configure', 'Configure', '配置'],
    ['c.listener.disabled', 'This listener is disabled: its certificates are kept but not served until it is enabled on the Listeners page.',
      '该监听已停用：其证书保留，但在“监听”页面启用之前不会提供。'],
    ['c.status.serving', 'Serving on {list}', '在 {list} 上提供'],
    ['c.status.not', 'Not served', '未提供'],
    ['c.status.not.dirty', 'Not served yet — Save and apply', '尚未提供：保存并应用后生效'],
    ['c.status.not.disabled', 'Not served: disabled', '未提供：已停用'],
    ['c.status.not.error', 'Not served: the files do not load', '未提供：文件无法加载'],
    ['c.status.not.tls', 'Not served: no TLS listener', '未提供：没有 TLS 监听'],
    ['c.status.checking', 'Checking…', '检查中…'],
    ['c.status.unknown', 'Not checked', '尚未检查'],
    ['c.chain', '{n} certificates', '{n} 张证书'],
    ['c.add', 'Add certificate', '添加证书'], ['c.add.title', 'Add certificate', '添加证书'],
    ['c.add.note', 'The files are read on the fit host, by path, when the config is applied. All TLS listeners serve it, the listeners automatic HTTPS makes included; a listener may have its own instead. New certificates are checked here before they are added, but only Save and apply serves them.',
      '文件按路径在 fit 所在主机上读取，在配置应用时生效。所有 TLS 监听都提供它（含自动 HTTPS 生成的监听）；也可以只加到某个监听。新证书会先在这里检查，但只有保存并应用后才会提供。'],
    ['c.edit.title', 'Edit certificate', '编辑证书'],
    ['c.edit.note', 'The files are read on the fit host when the config is applied. Moving the certificate to another listener changes which clients are served it; its files and state stay.',
      '文件按路径在 fit 所在主机上读取，在配置应用时生效。把证书移到另一个监听会改变哪些客户端会收到它；其文件与启停状态保持不变。'],
    ['c.listener', 'Served by', '提供者'], ['c.certfile', 'Certificate file', '证书文件'], ['c.keyfile', 'Key file', '私钥文件'],
    ['c.state', 'State', '状态'], ['c.on', 'Enabled', '已启用'], ['c.off', 'Disabled', '已停用'],
    ['c.on.done', 'Enabled in the draft — Save and apply.', '已在草稿中启用，保存并应用后生效。'],
    ['c.off.done', 'Disabled in the draft — Save and apply. Its files and settings are kept.', '已在草稿中停用，保存并应用后生效。其文件与设置保留。'],
    ['c.add.done', 'Added to the draft — Save and apply to serve it.', '已加入草稿，保存并应用后开始提供。'],
    ['c.edit.done', 'Saved to the draft — Save and apply.', '已保存到草稿，保存并应用后生效。'],
    ['c.move.done', 'Moved to {where} in the draft — Save and apply.', '已在草稿中移到 {where}，保存并应用后生效。'],
    ['c.del.q', 'Delete the certificate {file} from {where}? A client then falls to the next certificate for its names. Save and apply to stop serving it.',
      '从 {where} 删除证书 {file}？客户端随后会拿到其名称的下一个匹配证书。保存并应用后停止提供。'],
    ['c.del.done', 'Deleted from the draft — Save and apply.', '已从草稿删除，保存并应用后生效。'],
    ['c.need.files', 'Enter the certificate file and the key file.', '请填写证书文件与私钥文件。'],
    ['c.form.check', 'Check the files', '检查文件'],
    ['c.form.need', 'Enter both files before checking them.', '检查前请先填写两个文件。'],
    ['c.form.dup', 'The same certificate and key are already configured for {where}.', '相同的证书与私钥已配置在 {where}。'],
    ['c.form.expired', 'This certificate has expired; browsers refuse it.', '该证书已过期，浏览器会拒绝它。'],
    ['c.form.disabled.listener', 'The listener {name} is disabled; the certificate is kept but not served until it is enabled.', '监听 {name} 已停用；证书会保留，但在启用该监听前不会提供。'],
    ['c.form.hint.cert', 'The certificate followed by any intermediates, as a path on the fit host.', '证书及其中间证书，填写 fit 所在主机上的路径。'],
    ['c.form.hint.key', 'The private key, as a path on the fit host. This page never shows the key itself.', '私钥，填写 fit 所在主机上的路径。本页从不显示私钥内容。'],
    ['c.form.duplicate.check', 'Checking for another entry with the same files…', '正在检查是否有相同文件的条目…'],
    ['c.ask.expiring', 'The certificate for {names} on {listener} expires in {days} days. What should I do, and what happens if I do nothing?',
      '监听 {listener} 上为 {names} 提供的证书将在 {days} 天后过期。应该怎么做？如果什么都不做会怎样？'],
    ['c.ask.notserved', 'The certificate {file} is configured for {where} but is not served. Why, and what should I fix?',
      '证书 {file} 已配置在 {where}，但没有在提供。原因是什么？应该修复什么？'],
    ['c.ask.expired', 'The certificate for {names} on {listener} expired {days} days ago. What still works, and what should I do?',
      '监听 {listener} 上为 {names} 提供的证书已在 {days} 天前过期。现在还有什么能用？应该怎么做？'],
    ['c.tls', 'Other TLS settings', '其余 TLS 设置'],
    ['c.tls.note', 'Each listener\'s remaining TLS: the ACME names, on-demand TLS, a client CA and the versions. The certificates are managed above; these settings are part of the same draft.',
      '各监听其余的 TLS 设置：ACME 名称、按需 TLS、客户端 CA 与版本。证书在上方管理；这些设置同样属于草稿。'],
    ['c.nolisteners', 'No listener in the config has TLS yet. Add a certificate to all TLS listeners, or enable TLS on a listener.', '配置中还没有启用 TLS 的监听。可以把证书添加到“全部 TLS 监听”，或在监听上启用 TLS。'],
    ['c.raw.note', 'This is the listeners and certificates members of the config: every listener, whole, and every certificate from files that all TLS listeners share.', '这是配置的 listeners 与 certificates 成员：全部监听的完整内容，以及所有 TLS 监听共用的文件证书。'],
    ['c.port', 'Listener {port}', '监听 {port}'],
    ['c.port.note', 'Only this listener\'s certificates and settings are shown; the shared certificates are above, and every listener is on the full page.', '下面只显示该监听的证书与设置；共用的证书在上方，全部监听在完整页面中。'],
    ['c.certs.port', 'Certificates of {port}', '{port} 的证书'],
    ['c.tls.port', '{port} TLS', '{port} 的 TLS'],
    ['c.noport', 'No listener is named {port}.', '没有名为 {port} 的监听。'],
    ['c.auto.note', 'HTTPS by default makes the listeners for a config that writes none: HTTPS on https_port, with certificates for the routes\' and hosts\' names, and HTTP on http_port only to redirect. A listener whose tls is empty gets its certificates too.', '默认 HTTPS 为未写监听的配置生成监听：在 https_port 上提供 HTTPS，为路由与 hosts 中的名称获取证书，并在 http_port 上仅作重定向。tls 为空的监听也因此获得证书。'],
    ['c.auto.port', 'The listener {port}, made by automatic HTTPS', '自动 HTTPS 生成的监听 {port}'],
    ['c.acme.port', 'ACME settings for the listener {port}', '监听 {port} 的 ACME 设置'],
    ['ca.title', 'Certificate authority', '证书颁发机构'],
    ['ca.pick', 'CA', 'CA'],
    ['ca.note', 'Pick the CA that obtains the certificates. acme.directory below stays editable, so another CA\'s directory URL works too.',
      '选择获取证书的 CA。下面的 acme.directory 仍可编辑，因此也可以填其他 CA 的 directory URL。'],
    ['ca.le', "Let's Encrypt", "Let's Encrypt"],
    ['ca.zerossl', 'ZeroSSL', 'ZeroSSL'],
    ['ca.zerossl.eab', 'ZeroSSL registers an account only with external account binding: generate EAB credentials in its dashboard\'s Developer section, then fill kid and hmac_key below.',
      'ZeroSSL 只有在带 external account binding 时才注册账户：在其控制台的 Developer 区生成 EAB 凭据，然后填写下面的 kid 与 hmac_key。'],
    ['ca.zerossl.link', 'ZeroSSL\'s Developer section', 'ZeroSSL 的 Developer 区'],
    ['ca.zerossl.add', 'Add the external account binding', '添加 external account binding'],
    ['ca.zerossl.added', 'external_account_binding is set below: fill kid and hmac_key with the values ZeroSSL gives.',
      '下面已设置 external_account_binding：请填入 ZeroSSL 给出的 kid 与 hmac_key。'],
    ['ca.custom', 'Custom', '自定义'],
    ['ca.custom.note', 'Type the CA\'s directory URL in acme.directory below; Let\'s Encrypt\'s staging CA is one when trying a change.',
      '在下面的 acme.directory 中填入该 CA 的 directory URL；试验改动时可用 Let\'s Encrypt 的 staging CA。'],
    ['ca.ask', 'Which certificate authority should this fit use, and how do I set up ZeroSSL\'s external account binding?',
      '这个 fit 应该用哪个证书颁发机构？ZeroSSL 的 external account binding 怎么配置？'],
    // cache / 缓存
    ['z.routes', 'Cached routes', '缓存的路由'],
    ['z.routes.note', 'Routes with the cache middleware: its zone, sizes and rules are set in each route\'s middleware.', '带 cache 中间件的路由：缓存区、大小与规则在各路由的中间件中设置。'],
    ['z.routes.none', 'No route has the cache middleware.', '没有带 cache 中间件的路由。'],
    ['z.zone', 'Zone', '缓存区'], ['z.keys', 'Keys', '键'], ['z.bytes', 'Memory', '内存'], ['z.disk', 'Disk entries', '磁盘条目'],
    ['z.diskbytes', 'Disk', '磁盘'], ['z.path', 'Disk path', '磁盘路径'], ['z.none', 'No cache zone is in use: add the cache middleware to a route.', '没有使用中的缓存区：在路由中添加 cache 中间件。'],
    ['z.purge', 'Purge', '清除'], ['z.purgeall', 'Purge all', '全部清除'], ['z.anyzone', 'Every zone', '所有缓存区'],
    ['z.urls', 'URLs, one per line (absolute, as requests name them)', 'URL，每行一个（绝对 URL，与请求一致）'],
    ['z.tags', 'Tags, one per line (Cache-Tag / Surrogate-Key)', '标签，每行一个（Cache-Tag / Surrogate-Key）'],
    ['z.all', 'Everything in the zone', '清除缓存区中的全部内容'], ['z.purged', '{n} keys purged.', '已清除 {n} 个键。'],
    ['z.need', 'Name URLs, tags, or everything.', '请填写 URL、标签，或选择全部清除。'],
    ['z.all.q', 'Purge everything zone {zone} keeps?', '清除缓存区 {zone} 中的全部内容？'], ['z.every', 'every zone', '所有缓存区'],
    // system / 系统
    ['role.note', 'A role set here starts when the config is applied, and stops when it is left out. Its own pages show in this menu once it runs.',
      '在这里设置的角色在配置应用后启动，移除后停止。角色运行后，其页面会出现在菜单中。'],
    ['pprof.note', 'While pprof is set, the Admin API serves Go\'s runtime profiles at /debug/pprof/ on its own address (admin.address, 127.0.0.1:2019 by default), behind its token; the console does not serve them. Save and apply turns them on or off at once, with no restart; leave pprof out when done. Then, for example: go tool pprof http://127.0.0.1:2019/debug/pprof/profile?seconds=30',
      '设置 pprof 后，Admin API 在其自己的地址（admin.address，默认 127.0.0.1:2019）的 /debug/pprof/ 上提供 Go 运行时的性能剖析数据，需其令牌访问；控制台不提供。“保存并应用”后立即开启或关闭，无需重启；用完后移除 pprof。例如：go tool pprof http://127.0.0.1:2019/debug/pprof/profile?seconds=30'],
    ['other.none', 'Every member of the config has its own page.', '配置的每个成员都有自己的页面。'],
    ['j.draft', 'Draft', '草稿'], ['j.effective', 'Effective', '生效配置'],
    ['j.note', 'The whole config as JSON, admin aside when fit keeps its config in admin.store. Edits here are the same draft the forms edit; Save and apply checks it and applies it as one.',
      '整个配置的 JSON（fit 使用 admin.store 保存配置时不含 admin）。这里的修改与各表单编辑的是同一份草稿；“保存并应用”会校验并整体应用。'],
    ['j.bad', 'Does not parse: {e}', '无法解析：{e}'], ['j.import', 'Open file', '打开文件'], ['j.drop', 'Drop a .json file to load it into the editor', '放下 .json 文件以载入编辑器'], ['j.export', 'Download', '下载'],
    ['j.format', 'Format', '格式化'], ['j.eff.note', 'The config as it runs: the base config with what the providers provide, read only.', '实际运行的配置：基础配置加上各配置来源提供的内容，只读。'],
    ['j.precedence', 'Precedence', '优先级'], ['j.sources', 'Sources', '来源'], ['j.path', 'Path', '路径'], ['j.source', 'Source', '来源'],
    ['v.version', 'Config version', '配置版本'], ['v.applied', 'Applied', '应用时间'], ['v.source', 'Source', '来源'], ['v.size', 'Size', '大小'],
    ['v.etag', 'ETag', 'ETag'], ['v.running', 'running', '运行中'], ['v.view', 'View', '查看'], ['v.rollback', 'Roll back', '回滚'],
    ['v.title', 'Config version {v}', '配置版本 {v}'], ['v.review', 'rolling back to {v}, as a new version', '回滚到 {v}（作为新版本）'], ['v.rollback.q', 'Apply {v} again, as a new version?', '将 {v} 重新应用为一个新版本？'],
    ['v.dirty.q', 'Rolling back discards the changes not saved. Go on?', '回滚会放弃尚未保存的修改。继续？'],
    ['v.done', 'Applied {v} again, as {new}.', '已重新应用 {v} 为 {new}。'],
    ['v.note', 'The configs applied, newest first, as many as fit keeps, each as v<number>-<start of its hash>. Rolling back applies an old one again as a new version.',
      '已应用的配置，最新的在前，保留数量由 fit 决定，每项为 v<序号>-<哈希前几位>。回滚即把旧配置重新应用为新版本。']
  ];

  var ROLES = { tunnel: 1, llm: 1 };
  // The config's members the Global menu edits, and those edited on a page of their own: the feature pages in
  // features.js, and the protocol pages above. A member in ELSEWHERE is not listed by the "other" page either.
  // Global 菜单编辑的成员，以及在各自独立页面编辑的成员（features.js 中的功能页面与上面的协议页面）。“其他”页面也不再列出它们。
  var SYS = ['log', 'access_log', 'telemetry', 'metrics', 'pprof', 'limits', 'engine', 'providers'];
  var ELSEWHERE = { listeners: 1, routes: 1, upstreams: 1, services: 1, hosts: 1, auto_https: 1, acme: 1, admin: 1, cache: 1,
    tunnel: 1, llm: 1, webrtc: 1, streaming: 1, media_auth: 1, sync: 1, bittorrent: 1 };
  var SYS_ICONS = { log: 'log', access_log: 'book', telemetry: 'activity', metrics: 'activity', pprof: 'zap', limits: 'shield', engine: 'cpu',
    providers: 'plug', other: 'cube' };

  // restMembers is the config's members that no other page edits: what the "other" page owns. / 其余无页面编辑的成员。
  function restMembers(C) {
    return C.sections().filter(function (s) { return !ELSEWHERE[s] && SYS.indexOf(s) < 0; });
  }

  function isForward(r) { return !!(r && r.handler && r.handler.module === 'forward_proxy'); }
  function isCached(r) { return !!(r && (r.middleware || []).some(function (m) { return m && m.module === 'cache'; })); }
  function uniqueName(list, base) {
    var names = {};
    (list || []).forEach(function (x) { if (x && x.name) names[x.name] = 1; });
    for (var i = 1; ; i++) if (!names[base + '-' + i]) return base + '-' + i;
  }

  // Where each problem is edited. / 每个问题所在的编辑页面。
  var placed = false;
  function places(C) {
    if (placed) return;
    placed = true;
    C.place(function (path, d) {
      var m = /^([A-Za-z_]+)(?:\[(\d+)\])?/.exec(path);
      if (!m) return null;
      var sec = m[1], i = m[2];
      switch (sec) {
        case 'listeners': return /^listeners\[\d+\]\.tls\b/.test(path) ? '#/gw.tls/certs' : '#/gw.listeners/listeners';
        case 'routes': return i != null && isForward((d.routes || [])[+i]) ? '#/gw.forward/routes' : '#/gw.reverse/routes';
        case 'upstreams': return '#/gw.reverse/upstreams';
        case 'services': return '#/gw.l4/services';
        case 'hosts': return '#/hosts/hosts';
        case 'auto_https': case 'acme': return '#/gw.tls/' + sec;
        case 'admin': return null;
        // The feature members' pages are registered by features.js (sync's by sync/sync.js, bittorrent's by
        // bittorrent/bittorrent.js); nothing here claims them, or the "other" page, which no longer edits them.
        // 功能成员的页面由 features.js 注册（sync 的由 sync/sync.js，bittorrent 的由 bittorrent/bittorrent.js）；
        // 此处不认领它们，也不再指向“其他”页面。
        case 'tunnel': case 'llm': case 'webrtc': case 'streaming': case 'media_auth': case 'sync': case 'bittorrent': return null;
      }
      return SYS.indexOf(sec) >= 0 ? '#/sys.config/' + sec : '#/sys.config/other';
    });
  }

  // edit is the route of a page that edits the config; opts.members are the config members it edits (for the
  // UI/.conf/.yaml/.json tabs), opts.rawNote a note shown above the raw text. / 编辑配置的页面路由；opts 见 config.js 的 page。
  function edit(UI, sh, nav, title, render, opts) {
    var C = FitConfig.with(UI);
    places(C);
    var el = sh.page(nav, title);
    return C.page(el, sh, render, opts);
  }
  function members(names) { return { members: names }; }

  function chips(UI, list) { return list.filter(Boolean).map(function (x) { return typeof x === 'string' ? UI.h('span.muted.small', x) : x; }); }

  // askOf is an Ask AI button (ai/ask.js), or null without the assistant. / “问 AI”按钮，没有助手时为 null。
  function askOf(spec, o) { return window.FitAI && FitAI.askButton ? FitAI.askButton(spec, o) : null; }
  // routeAsk asks diagnose about a route: its name as the input route, its match, handler and upstream as the
  // selection. / routeAsk 让 diagnose 诊断一条路由：名称为输入 route，匹配、处理器与上游为选中项。
  function routeAsk(UI, r) {
    return function () {
      var m = (r && r.match) || {}, p = (r && r.handler && r.handler.params) || {};
      var name = (r && r.name) || [].concat(m.host || [], m.path || []).join(' ') || '?';
      return { skill: 'diagnose', message: UI.t('r.ask', { name: name }), inputs: { route: (r && r.name) || '' },
        selection: { route: { name: r && r.name, match: r && r.match, handler: r && r.handler && r.handler.module,
          upstream: typeof p.upstream === 'string' ? p.upstream : undefined, listeners: r && r.listeners,
          middleware: ((r && r.middleware) || []).map(function (mw) { return mw && mw.module; }) } } };
    };
  }
  // upstreamAsk asks diagnose about an upstream with backends down: the routes that proxy to it as the input route.
  // upstreamAsk 让 diagnose 诊断有后端不可用的上游：代理到它的路由作为输入 route。
  function upstreamAsk(UI, u, hl, routes) {
    return function () {
      var names = (routes || []).filter(function (r) {
        var p = r && r.handler && r.handler.params;
        return p && p.upstream === u.name;
      }).map(function (r) { return r.name; }).filter(Boolean);
      return { skill: 'diagnose', message: UI.t('u.ask', { name: u.name, down: hl.all - hl.up, all: hl.all }),
        inputs: { route: names.join(', ') },
        selection: { upstream: { name: u.name, addresses: u.addresses, load_balancing: u.load_balancing, up: hl.up, all: hl.all,
          backends: hl.backends }, routes: names } };
    };
  }

  function routeChips(UI, r) {
    var h = UI.h, m = (r && r.match) || {}, out = [];
    if (r && r.handler && r.handler.module) out.push(UI.badge(r.handler.module, 'primary'));
    (m.host || []).slice(0, 2).forEach(function (x) { out.push(h('code.small', x)); });
    (m.path || []).slice(0, 2).forEach(function (x) { out.push(h('code.small', x)); });
    if (m.method && m.method.length) out.push(h('span.muted.small', m.method.join(',')));
    var p = r && r.handler && r.handler.params;
    if (p && p.upstream) out.push(h('span.muted.small', '→ ' + p.upstream));
    if (r && r.listeners && r.listeners.length) out.push(h('span.muted.small', '@' + r.listeners.join(',')));
    out.push(askOf(routeAsk(UI, r), { label: false }));
    return chips(UI, out);
  }

  // ---- Reverse proxy / 反向代理 ----
  WB.module({
    id: 'gw.reverse', server: 'admin', group: 'gateway', order: 3, icon: 'route', label: 'm.reverse', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'routes', icon: 'route', label: 's.routes' }, { id: 'upstreams', icon: 'server', label: 's.upstreams' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      var sel = 'all';
      // deep is the ?handler=<module> the page was entered with, so that an Engine menu link lands on that handler's
      // routes: it is applied once per visit, and a tab clicked afterwards keeps its own choice.
      // deep 是进入页面时的 ?handler=<module>，使引擎菜单的链接落到该处理器的路由上：每次访问只采用一次，之后点击的标签页保留
      // 自己的选择。
      var deep = null;
      function routesPage() {
        deep = null;
        edit(UI, sh, 'routes', t('s.routes'), function (body) {
          var C = FitConfig.with(UI), port = C.pagePort();
          // ?mw=1 narrows the list to the routes that take middleware (the Listeners menu's Other middleware).
          // ?mw=1 把列表限定为带中间件的路由（监听菜单的“其他中间件”）。
          var mw = /[?&]mw=1\b/.test(location.hash);
          function hasMW(r) { return ((r && r.middleware) || []).some(function (m) { return m && m.module !== 'cache'; }); }
          var rs = (C.draft.routes || []).filter(function (r) { return !isForward(r) && C.servesPort(r, port) && (!mw || hasMW(r)); });
          var mods = {};
          rs.forEach(function (r) { if (r && r.handler && r.handler.module) mods[r.handler.module] = (mods[r.handler.module] || 0) + 1; });
          // A problem's link wins over the deep link, so that its route is shown even when filtered. / 问题链接优先于深链，使其路由显示。
          var want = null;
          var q = /[?&]handler=([^&]+)/.exec(location.hash);
          if (q) { try { want = decodeURIComponent(q[1]); } catch (e) { want = q[1]; } }
          if (C.focus && C.focus.indexOf('routes') === 0) { sel = 'all'; deep = want || deep; } else if (want && mods[want] && want !== deep) {
            sel = want;
            deep = want;
          }
          if (sel !== 'all' && !mods[sel]) sel = 'all';
          var items = [['all', t('r.all') + ' · ' + rs.length]].concat(Object.keys(mods).sort().map(function (k) { return [k, k + ' · ' + mods[k]]; }));
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('r.reverse.note')));
          if (port) body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('r.port', { port: port }), ' ', t('r.port.note'), ' ',
            h('a', { href: '#/gw.reverse/routes' }, t('r.all'))));
          body.appendChild(UI.tabs(items, sel, function (k) { sel = k; C.redraw(); }));
          body.appendChild(C.section('routes', {
            noDoc: true, addLabel: t('r.add'), empty: t('r.none'),
            filter: function (r) { return !isForward(r) && C.servesPort(r, port) && (!mw || hasMW(r)) && (sel === 'all' || (r && r.handler && r.handler.module) === sel); },
            make: function (arr) {
              var mod = sel === 'all' ? 'proxy' : sel;
              var r = { name: uniqueName(arr, 'route'), handler: { module: mod } };
              var ups = C.draft.upstreams || [];
              if (mod === 'proxy' && ups.length && ups[0].name) r.handler.params = { upstream: ups[0].name };
              if (port) r.listeners = [port];
              return r;
            },
            chips: function (r) { return routeChips(UI, r); }
          }));
        }, { members: ['routes'], rawNote: t('r.raw.note') });
      }
      function upstreamsPage() {
        var el = sh.page('upstreams', t('s.upstreams'));
        var health = {};
        UI.api('GET', '/api/status').then(function (st) {
          (st.upstreams || []).forEach(function (u) {
            health[u.name] = { up: u.backends.filter(function (b) { return b.up; }).length, all: u.backends.length,
              backends: u.backends.map(function (b) { return { address: b.address, up: b.up, probed_down: b.probed_down, in_flight: b.in_flight, succeeded: b.succeeded, failed: b.failed }; }) };
          });
        }).catch(function () { /* health is extra / 健康状态只是附加信息 */ }).then(function () {
          var C = FitConfig.with(UI);
          places(C);
          C.page(el, sh, function (body) {
            body.appendChild(C.section('upstreams', {
              addLabel: t('u.add'),
              make: function (arr) { return { name: uniqueName(arr, 'backend'), addresses: ['127.0.0.1:8081'] }; },
              chips: function (u) {
                var hl = u && health[u.name];
                return chips(UI, [
                  t('u.addrs', { n: ((u && u.addresses) || []).length }),
                  u && u.load_balancing ? UI.badge(u.load_balancing) : null,
                  hl ? UI.badge(t('u.up', hl), hl.up === hl.all ? 'ok' : hl.up ? 'warn' : 'danger', true) : null,
                  hl && hl.up < hl.all ? askOf(upstreamAsk(UI, u, hl, C.draft.routes), { label: false }) : null
                ]);
              }
            }));
          }, { members: ['upstreams'] });
        });
      }
      return { routes: { 'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.reverse'); },
        'routes': routesPage, 'upstreams': upstreamsPage } };
    }
  });

  // ---- Forward proxy / 正向代理 ----
  WB.module({
    id: 'gw.forward', server: 'admin', group: 'gateway', order: 4, icon: 'forward', label: 'm.forward', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'routes', icon: 'forward', label: 'm.forward' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      return {
        routes: {
          'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.forward'); },
          'routes': function () {
            edit(UI, sh, 'routes', t('m.forward'), function (body) {
              var C = FitConfig.with(UI), port = C.pagePort();
              body.appendChild(h('div.callout', UI.icon('info'), ' ', t('fw.note')));
              if (port) body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('r.port', { port: port }), ' ', t('r.port.note'), ' ',
                h('a', { href: '#/gw.forward/routes' }, t('r.all'))));
              var socks = (C.draft.listeners || []).filter(function (l) { return l && (l.socks || (l.protocols || []).indexOf('socks') >= 0); });
              if (socks.length) {
                body.appendChild(h('div.row', UI.icon('listen'), h('span', t('fw.socks', { list: '' })),
                  socks.map(function (l) { return h('a', { href: '#/gw.listeners/listeners' }, UI.badge((l.name || '?') + ' ' + (l.address || ''), 'info')); })));
              }
              body.appendChild(C.section('routes', {
                noDoc: true, addLabel: t('fw.add'), empty: t('fw.none'),
                filter: function (r) { return isForward(r) && C.servesPort(r, port); },
                make: function (arr) {
                  var r = { name: uniqueName(arr, 'forward'), match: { method: ['CONNECT'] },
                    handler: { module: 'forward_proxy', params: { clients: ['127.0.0.1/32'], ports: [443] } } };
                  if (port) r.listeners = [port];
                  return r;
                },
                chips: function (r) {
                  var p = (r && r.handler && r.handler.params) || {};
                  return chips(UI, [(p.clients || []).length ? h('span.muted.small', (p.clients || []).join(', ')) : null,
                    (p.ports || []).length ? h('span.muted.small', ':' + p.ports.join(',')) : null,
                    r && r.listeners && r.listeners.length ? h('span.muted.small', '@' + r.listeners.join(',')) : null]);
                }
              }));
            }, { members: ['routes'], rawNote: t('r.raw.note') });
          }
        }
      };
    }
  });

  // ---- L4 / 四层代理 ----
  WB.module({
    id: 'gw.l4', server: 'admin', group: 'gateway', order: 5, icon: 'layers', label: 'm.l4', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'services', icon: 'layers', label: 's.services' }],
    setup: function (UI, sh) {
      var t = UI.t;
      return {
        routes: {
          'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.l4'); },
          'services': function () {
            edit(UI, sh, 'services', t('s.services'), function (body) {
              var C = FitConfig.with(UI), port = C.pagePort();
              if (port) body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('r.port', { port: port }), ' ', t('r.port.note'), ' ',
                h('a', { href: '#/gw.l4/services' }, t('r.all'))));
              body.appendChild(C.section('services', {
                addLabel: t('sv.add'),
                filter: function (x) { return C.servesPort(x, port); },
                make: function (arr) {
                  var ups = C.draft.upstreams || [], ls = (C.draft.listeners || []).filter(function (l) { return (l.protocols || []).indexOf('tcp') >= 0 || (l.protocols || []).indexOf('udp') >= 0; });
                  // A service runs on a tcp or udp listener: the port named, when it serves those, else the first one that does.
                  // 服务运行在 tcp 或 udp 监听上：所指的端口提供这些协议时用它，否则用第一个提供的。
                  var on = port && ls.some(function (l) { return l.name === port; }) ? port : ls.length && ls[0].name ? ls[0].name : '';
                  return { name: uniqueName(arr, 'service'), listeners: on ? [on] : [], upstream: ups.length && ups[0].name ? ups[0].name : '' };
                },
                chips: function (s) {
                  return chips(UI, [s && s.listeners && s.listeners.length ? '@' + s.listeners.join(',') : null,
                    s && s.upstream ? '→ ' + s.upstream : null,
                    s && s.proxy_protocol ? UI.badge('proxy_protocol ' + s.proxy_protocol) : null]);
                }
              }));
            }, members(['services']));
          }
        }
      };
    }
  });

  // ---- TLS / 证书 ----
  WB.module({
    id: 'gw.tls', server: 'admin', group: 'gateway', order: 6, icon: 'lock', label: 'm.tls', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'certs', icon: 'shield', label: 's.certs' }, { id: 'auto_https', icon: 'lock', label: 's.auto_https' }, { id: 'acme', icon: 'key', label: 's.acme' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      // certs is the certificates page: what the running config serves, in one table with each certificate's
      // listener, names, source, issuer, validity and details; then the certificates from files the draft holds,
      // grouped by the listeners that serve them (all TLS listeners, then each listener's own), each row with its
      // order, files, what the files say, its state and whether it serves now; then the listeners' remaining TLS
      // settings. Add, edit, move, turn on or off, check and delete all change the draft, and the page says so until
      // Save and apply. / certs 即证书页：先是运行中的配置所服务的证书，一张表列出监听、名称、来源、签发者、有效期与详情；
      // 然后是草稿中从文件加载的证书，按提供它们的监听分组（全部 TLS 监听，然后各监听自己的），每行有顺序、文件、文件内容、
      // 启停与当前是否在提供；最后是各监听其余的 TLS 设置。添加、编辑、移动、启停、检查与删除都只改草稿，页面会说明直到
      // “保存并应用”才生效。
      function certs() {
        var C = FitConfig.with(UI), port = C.pagePort();
        // read is the running config's certificates, as GET /status answered them; insp is what each configured
        // pair says, by cert_file and key_file. / read 为运行中配置的证书（GET /status）；insp 为每个已配置文件对的内容。
        var read = { all: [], listeners: {}, at: 0, err: null, busy: false };
        var insp = { byKey: {}, at: 0, err: null, busy: false };
        var filter = 'all';
        var boxes = { summary: null, served: null, configured: null, tls: null };
        var started = false;

        function days(iso) {
          var ms = Date.parse(iso);
          return isNaN(ms) ? null : Math.floor((ms - Date.now()) / 86400e3);
        }
        // expiry is how long a certificate has left, as the badge the page shows everywhere. / 证书剩余有效期的徽标。
        function expiry(iso) {
          var d = days(iso);
          if (d == null) return null;
          return UI.badge(d < 0 ? t('cf.c.expired') : t('cf.c.left', { n: d }), d < 0 ? 'danger' : d <= 14 ? 'warn' : 'ok', true);
        }
        function shortPath(p) {
          p = String(p || '');
          var i = p.lastIndexOf('/');
          return i < 0 ? p : p.slice(i + 1) || p;
        }
        // elidePath keeps a file path's start and its file name, which is what tells two paths apart in a table.
        // elidePath 保留路径开头与文件名，表格中据此分辨两个路径。
        function elidePath(p) {
          p = String(p || '');
          if (p.length <= 52) return p;
          var parts = p.split('/'), base = parts.pop();
          return '…/' + parts.slice(-3).join('/') + '/' + base;
        }
        function keyOf(cc) { return ((cc && cc.cert_file) || '') + '\n' + ((cc && cc.key_file) || ''); }
        function callout(kind, name, text) {
          return h('div.callout' + (kind ? '.callout--' + kind : ''), UI.icon(name || 'info'), ' ', text);
        }
        function namesNode(names, limit) {
          names = names || [];
          var out = names.slice(0, limit).map(function (n) { return UI.badge(n); });
          if (names.length > limit) {
            var more = UI.badge('+' + (names.length - limit), '');
            more.title = names.slice(limit).join(', ');
            out.push(more);
          }
          if (!out.length) out.push(h('span.muted.small', '—'));
          return h('div.row', { style: { gap: '4px' } }, out);
        }
        // iconBtn is a button with an icon only, named for people who cannot see it. / 只有图标的按钮，带可读的名称。
        function iconBtn(label, name, fn, cls) {
          var b = UI.btn('', name, fn, cls || 'ghost sm');
          b.title = label;
          b.setAttribute('aria-label', label);
          return b;
        }

        // groups lists the configured certificates by where they are written: the config's, which every TLS
        // listener serves, then each listener's own. / groups 按配置中的位置分组：配置自身的（每个 TLS 监听都提供），
        // 然后各监听自己的。
        function groups() {
          var out = [];
          var g = { global: true, owner: -1, label: t('c.source.file.all'), note: t('c.group.all.note'), arr: C.draft.certificates || [] };
          g.rows = g.arr.map(function (cc, i) { return { g: g, cc: cc, ci: i, owner: -1 }; });
          out.push(g);
          (C.draft.listeners || []).forEach(function (l, li) {
            if (!l || !l.tls) return;
            if (port && l.name !== port) return;
            var lg = { global: false, owner: li, l: l, li: li, label: (l.name || '#' + (li + 1)) + (l.address ? ' · ' + l.address : ''),
              note: t('c.group.listener.note'), arr: l.tls.certificates || [] };
            lg.rows = lg.arr.map(function (cc, i) { return { g: lg, cc: cc, ci: i, owner: li }; });
            out.push(lg);
          });
          return out;
        }
        function allRows() {
          var out = [];
          groups().forEach(function (g) { out = out.concat(g.rows); });
          return out;
        }
        function inspectOf(cc) { return cc ? insp.byKey[keyOf(cc)] : null; }
        function tlsListeners() { return (C.draft.listeners || []).filter(function (l) { return l && l.tls; }); }
        // autoListeners are the listeners automatic HTTPS makes, as /api/status marks them: the https one, and the
        // http one that redirects to it. They are listeners like any other, served and configurable, with the flag
        // that says fit made them. / autoListeners 即自动 HTTPS 生成的监听，由 /api/status 标记：https 监听，以及重定向到
        // 它的 http 监听。它们与其他监听一样会被提供和配置，只是带有“由 fit 生成”的标记。
        function autoListeners() {
          var out = [];
          Object.keys(read.listeners).forEach(function (k) {
            var l = read.listeners[k];
            if (l && l.auto) out.push(l);
          });
          out.sort(function (a, b) {
            function rank(l) { return l.name === 'https' ? 0 : l.name === 'http' ? 1 : 2; }
            return rank(a) - rank(b) || String(a.name).localeCompare(String(b.name));
          });
          return out;
        }
        function autoTLSListeners() { return autoListeners().filter(function (l) { return l.tls; }); }
        function autoOf(name) { var l = read.listeners[name]; return !!(l && l.auto); }
        function tlsCapable() { return tlsListeners().length > 0 || autoTLSListeners().length > 0; }
        function countBadge(n) {
          var b = UI.badge(String(n), '');
          b.title = t('c.group.certs', { n: n });
          return b;
        }
        function listenerOf(name) {
          var ls = C.draft.listeners || [];
          for (var i = 0; i < ls.length; i++) if (ls[i] && ls[i].name === name) return ls[i];
          return null;
        }
        function addrOf(name) {
          var l = read.listeners[name] || listenerOf(name);
          return (l && l.address) || '';
        }
        function whereOf(owner) {
          if (owner < 0) return t('c.source.file.all');
          var l = (C.draft.listeners || [])[owner];
          return (l && (l.name || l.address)) || ('#' + (owner + 1));
        }
        function servedBy(fp) {
          var out = [];
          if (!fp) return out;
          read.all.forEach(function (c) { if (c.fingerprint === fp && out.indexOf(c.listener) < 0) out.push(c.listener); });
          return out;
        }
        // matchConfigured finds the configured certificate with fp, for a fit whose /status does not say its
        // source yet: its own listener's first, then the config's. / 为尚未报告来源的 fit 按指纹找到已配置的证书。
        function matchConfigured(fp, listener) {
          if (!fp) return null;
          var best = null;
          groups().forEach(function (g) {
            g.rows.forEach(function (r) {
              var info = inspectOf(r.cc);
              if (!info || !info.details || info.details.fingerprint !== fp) return;
              if (g.global) { if (!best) best = { scope: 'all', file: r.cc.cert_file }; return; }
              if (g.l && g.l.name === listener) best = { scope: 'listener', file: r.cc.cert_file };
            });
          });
          return best;
        }
        // sourceCell says where a served certificate comes from: whose file it is, or ACME. / 所服务证书的来源。
        function sourceCell(c) {
          var s = c.source, label;
          if (s === 'all' || s === 'listener') {
            label = s === 'all' ? t('c.source.file.all') : t('c.source.file.listener');
            return h('div', UI.badge(label, 'primary'),
              c.source_file ? h('div.small.muted', { title: c.source_file }, h('code', shortPath(c.source_file))) : null);
          }
          if (s === 'acme') return UI.badge('ACME', 'ok');
          if (s === 'on_demand') return UI.badge(t('c.source.on_demand'), 'info');
          var m = matchConfigured(c.fingerprint, c.listener);
          if (m) {
            return h('div', UI.badge(m.scope === 'all' ? t('c.source.file.all') : t('c.source.file.listener'), 'primary'),
              h('div.small.muted', h('code', shortPath(m.file))));
          }
          var l = listenerOf(c.listener), tls = l && l.tls;
          if (tls && tls.acme && tls.acme.length) return UI.badge('ACME', 'ok');
          if (tls && tls.on_demand) return UI.badge(t('c.source.on_demand'), 'info');
          return h('span.muted.small', t('c.source.none'));
        }

        // ---- the running config's certificates / 运行中配置的证书 ----
        function servedRows() { return read.all.filter(function (c) { return !port || c.listener === port; }); }
        function servedCounts() {
          var rows = servedRows(), soon = 0, expired = 0, ls = {};
          rows.forEach(function (c) {
            ls[c.listener] = 1;
            var d = days(c.not_after);
            if (d == null) return;
            if (d < 0) expired++; else if (d <= 14) soon++;
          });
          return { total: rows.length, soon: soon, expired: expired, listeners: Object.keys(ls).length };
        }
        function dueList(expiredOnly) {
          return servedRows().filter(function (c) {
            var d = days(c.not_after);
            return d != null && (expiredOnly ? d < 0 : d <= 14);
          }).sort(function (a, b) { return Date.parse(a.not_after) - Date.parse(b.not_after); }).slice(0, 5).map(function (c) {
            return ((c.names || []).slice(0, 2).join(', ') || '?') + ' · ' + c.listener;
          }).join('; ');
        }
        function servedAsk(c) {
          var d = days(c.not_after) || 0;
          return { skill: 'tls-acme',
            message: d < 0 ? t('c.ask.expired', { names: (c.names || []).slice(0, 3).join(', '), listener: c.listener, days: -d })
              : t('c.ask.expiring', { names: (c.names || []).slice(0, 3).join(', '), listener: c.listener, days: d }),
            inputs: { hosts: (c.names || []).join(', ') },
            selection: { certificate: { listener: c.listener, names: c.names, issuer: c.issuer, serial: c.serial, not_after: c.not_after,
              source: c.source, source_file: c.source_file, fingerprint: c.fingerprint } } };
        }
        function detailsCert(c) {
          var body = h('div.stack', UI.kv([
            [t('c.details.listener'), h('span', h('b', c.listener), ' ', h('code.small', addrOf(c.listener)))],
            [t('c.source'), sourceCell(c)],
            [t('c.details.names'), h('div.row', (c.names || []).map(function (n) { return UI.badge(n); }))],
            [t('c.details.subject'), c.subject || '—'],
            [t('c.details.issuer'), c.issuer || '—'],
            [t('c.details.serial'), h('code.small', c.serial || '—')],
            [t('c.details.valid'), UI.fmtTime(Date.parse(c.not_before) / 1000)],
            [t('c.details.until'), h('span', UI.fmtTime(Date.parse(c.not_after) / 1000), ' ', expiry(c.not_after))],
            [t('c.details.key'), c.key_type || '—'],
            [t('c.details.chain'), String(c.chain || 0)],
            [t('c.details.fingerprint'), h('code.small', c.fingerprint || '—')]
          ]));
          var ask = askOf(servedAsk(c), { label: false });
          if (ask) body.appendChild(h('div.btn-row', ask));
          UI.modal({
            title: t('c.details.title'), wide: true, body: body,
            actions: [{ label: t('c.details.copy.names'), onclick: function () { UI.copy((c.names || []).join(', ')); return false; } },
              { label: t('close') }]
          });
        }
        function servedContent() {
          var rows = servedRows(), soon = 0, expired = 0;
          rows.forEach(function (c) { var d = days(c.not_after); if (d == null) return; if (d < 0) expired++; else if (d <= 14) soon++; });
          var shown = rows;
          if (filter === 'soon') shown = rows.filter(function (c) { var d = days(c.not_after); return d != null && d >= 0 && d <= 14; });
          else if (filter === 'expired') shown = rows.filter(function (c) { var d = days(c.not_after); return d != null && d < 0; });
          var title = h('span', t('c.served'), ' ', UI.badge(String(rows.length), ''),
            read.busy ? h('span.small.muted', ' · ' + t('c.sum.reading')) : null);
          var body = h('div.stack',
            h('div.small.muted', t('c.served.note')),
            UI.tabs([['all', t('c.filter.all') + ' · ' + rows.length], ['soon', t('c.filter.soon') + ' · ' + soon],
              ['expired', t('c.filter.expired') + ' · ' + expired]], filter, function (k) { filter = k; paint(); }),
            UI.table([
              { label: t('cf.c.listener'), render: function (c) {
                return h('div', h('span', h('b', c.listener), autoOf(c.listener) ? [' ', UI.badge(t('cf.c.type.auto'), 'info')] : null),
                  h('div.small.muted', addrOf(c.listener)));
              } },
              { label: t('cf.c.names'), render: function (c) { return namesNode(c.names, 3); } },
              { label: t('c.source'), render: sourceCell },
              { label: t('cf.c.issuer'), render: function (c) { return h('span.small', c.issuer || '—'); } },
              { label: t('c.col.valid'), render: function (c) {
                return h('div.stack', { style: { gap: '2px' } }, h('div.small', UI.fmtTime(Date.parse(c.not_before) / 1000)), expiry(c.not_after));
              } },
              { label: '', cls: 'actions', render: function (c) {
                var out = [UI.btn(t('c.details'), 'file', function () { detailsCert(c); }, 'ghost sm')];
                var d = days(c.not_after);
                if (d != null && d <= 14) out.push(askOf(servedAsk(c), { label: false }));
                return h('span.btn-row', { style: { justifyContent: 'flex-end' } }, out);
              } }
            ], shown, { empty: rows.length ? t('c.served.empty.filter') : t('c.served.empty') }));
          var refreshBtn = iconBtn(t('refresh'), 'refresh', function () { UI.busy(refreshBtn, refresh()).catch(UI.fail); });
          return UI.card(title, body, h('div.btn-row', refreshBtn));
        }

        // ---- the configured certificates / 已配置的证书 ----
        function configCounts() {
          var rows = allRows(), enabled = 0;
          rows.forEach(function (r) { if (!r.cc.disabled) enabled++; });
          return { total: rows.length, enabled: enabled, disabled: rows.length - enabled };
        }
        function brokenCount() {
          var n = 0;
          allRows().forEach(function (r) {
            var info = inspectOf(r.cc);
            if (!r.cc.disabled && info && info.error) n++;
          });
          return n;
        }
        function orderCell(r) {
          var up = UI.btn('↑', null, function () { move(r, -1); }, 'ghost sm');
          up.title = t('c.order.up');
          up.setAttribute('aria-label', t('c.order.up'));
          up.disabled = UI.readOnly() || r.ci === 0;
          var down = UI.btn('↓', null, function () { move(r, 1); }, 'ghost sm');
          down.title = t('c.order.down');
          down.setAttribute('aria-label', t('c.order.down'));
          down.disabled = UI.readOnly() || r.ci >= r.g.arr.length - 1;
          return h('div.row', { style: { gap: '2px', flexWrap: 'nowrap' } }, h('b', String(r.ci + 1)), up, down);
        }
        function filesCell(r) {
          var cc = r.cc;
          return h('div.cert-files', h('code.small', { title: cc.cert_file || '' }, elidePath(cc.cert_file) || '—'),
            h('div.small.muted', { title: cc.key_file || '', style: { marginTop: '2px' } }, h('code', elidePath(cc.key_file) || '—')));
        }
        function detailsCell(r) {
          var info = inspectOf(r.cc);
          if (!info) return h('span.muted.small', insp.busy ? t('c.status.checking') : t('c.status.unknown'));
          if (info.error) {
            return h('div.stack', { style: { gap: '2px' } }, UI.badge(t('c.check.failed'), 'danger', true),
              h('div.small.muted.cert-error', { title: info.error }, info.error.length > 140 ? info.error.slice(0, 137) + '…' : info.error));
          }
          var d = info.details || {}, line = [expiry(d.not_after)];
          if (d.key_type) line.push(UI.badge(d.key_type, ''));
          if (d.chain > 1) line.push(UI.badge(t('c.chain', { n: d.chain }), ''));
          return h('div.stack', { style: { gap: '3px' } }, namesNode(d.names, 2), h('div.row', { style: { gap: '4px' } }, line));
        }
        function stateCell(r) {
          var cc = r.cc;
          var cb = h('input.state-bar__sw', { type: 'checkbox', checked: !cc.disabled, disabled: UI.readOnly(),
            title: t(cc.disabled ? 'c.off' : 'c.on'), 'aria-label': t('c.state') });
          cb.onchange = function () { toggle(r, cb.checked); };
          return h('span.row', { style: { flexWrap: 'nowrap', gap: '6px' } },
            UI.badge(t(cc.disabled ? 'c.off' : 'c.on'), cc.disabled ? 'warn' : 'ok', true), cb);
        }
        function statusCell(r) {
          var cc = r.cc, info = inspectOf(cc);
          if (cc.disabled) return UI.badge(t('c.status.not.disabled'), 'warn', true);
          if (info && info.error) return UI.badge(t('c.status.not.error'), 'danger', true);
          if (!info) return h('span.muted.small', insp.busy ? t('c.status.checking') : '—');
          var by = servedBy(info.details && info.details.fingerprint);
          if (by.length) {
            var label = by.length > 2 ? by.slice(0, 2).join(', ') + ' +' + (by.length - 2) : by.join(', ');
            var b = UI.badge(t('c.status.serving', { list: label }), 'ok', true);
            b.title = by.join(', ');
            return b;
          }
          if (read.at && !tlsCapable()) return UI.badge(t('c.status.not.tls'), '', true);
          return UI.badge(C.dirty ? t('c.status.not.dirty') : t('c.status.not'), C.dirty ? 'warn' : '', true);
        }
        // configuredAsk asks the tls-acme skill about a certificate configured but not served. / 就未提供的已配置证书询问
        // tls-acme 技能。
        function configuredAsk(r) {
          return function () {
            var info = inspectOf(r.cc);
            return { skill: 'tls-acme', message: t('c.ask.notserved', { file: r.cc.cert_file, where: r.g.label }),
              inputs: { hosts: ((info && info.details && info.details.names) || []).join(', ') },
              selection: { certificate: { cert_file: r.cc.cert_file, key_file: r.cc.key_file, scope: r.g.label,
                disabled: !!r.cc.disabled, error: info && info.error, fingerprint: info && info.details && info.details.fingerprint } } };
          };
        }
        // configuredDetails shows everything known of a configured certificate, and lets the files be checked again
        // without opening the editor. / 显示已配置证书的全部已知信息，并可在不打开编辑器的情况下再次检查文件。
        function configuredDetails(r) {
          var box = h('div');
          function content() {
            var info = inspectOf(r.cc), d = info && info.details;
            var out = h('div.stack', UI.kv([
              [t('c.details.listener'), r.g.label],
              [t('c.certfile'), h('code.small', r.cc.cert_file || '—')],
              [t('c.keyfile'), h('code.small', r.cc.key_file || '—')],
              [t('c.state'), UI.badge(t(r.cc.disabled ? 'c.off' : 'c.on'), r.cc.disabled ? 'warn' : 'ok', true)],
              [t('c.col.status'), statusCell(r)]
            ]));
            if (info && info.error) out.appendChild(callout('danger', 'alert', t('c.check.err', { e: info.error })));
            else if (!d) out.appendChild(callout(null, 'info', t('c.status.unknown')));
            else out.appendChild(UI.kv([
              [t('c.details.names'), h('div.row', (d.names || []).map(function (n) { return UI.badge(n); }))],
              [t('c.details.subject'), d.subject || '—'],
              [t('c.details.issuer'), d.issuer || '—'],
              [t('c.details.serial'), h('code.small', d.serial || '—')],
              [t('c.details.valid'), UI.fmtTime(Date.parse(d.not_before) / 1000)],
              [t('c.details.until'), h('span', UI.fmtTime(Date.parse(d.not_after) / 1000), ' ', expiry(d.not_after))],
              [t('c.details.key'), d.key_type || '—'],
              [t('c.details.chain'), String(d.chain || 0)],
              [t('c.details.fingerprint'), h('code.small', d.fingerprint || '—')]
            ]));
            var ask = !r.cc.disabled && (!d || (info && info.error)) ? askOf(configuredAsk(r), { label: false }) : null;
            if (ask) out.appendChild(h('div.btn-row', ask));
            return out;
          }
          UI.mount(box, content());
          var actions = [];
          if (!UI.readOnly()) {
            actions.push({ label: t('c.check'), onclick: function () {
              if (!r.cc.cert_file || !r.cc.key_file) { UI.toast(t('c.need.files'), 'error'); return false; }
              return checkOne(r.cc).then(function () { UI.mount(box, content()); return false; });
            } });
          }
          actions.push({ label: t('close') });
          UI.modal({ title: t('c.details.title'), wide: true, body: box, actions: actions });
        }
        function actionsCell(r) {
          var out = [iconBtn(t('c.details'), 'info', function () { configuredDetails(r); }),
            iconBtn(t('edit'), 'edit', function () { editCert(r); }),
            iconBtn(t('delete'), 'trash', function () { del(r); }, 'ghost sm danger')];
          out[1].disabled = out[2].disabled = UI.readOnly();
          var info = inspectOf(r.cc);
          if (!UI.readOnly() && !r.cc.disabled && (!info || info.error || servedBy(info.details && info.details.fingerprint).length === 0)) {
            var ask = askOf(configuredAsk(r), { label: false });
            if (ask) out.push(ask);
          }
          return h('span.btn-row', { style: { justifyContent: 'flex-end', flexWrap: 'nowrap' } }, out);
        }
        function groupCard(g) {
          var auto = g.global ? autoTLSListeners().length > 0 : false;
          var title = g.global
            ? h('span', t('c.source.file.all'), ' ', countBadge(g.rows.length), auto ? [' ', UI.badge(t('cf.c.type.auto'), 'info')] : null)
            : h('span', h('b', g.l.name || ('#' + (g.li + 1))), ' ', h('code.small', g.l.address || ''), ' ', countBadge(g.rows.length));
          var body = h('div.stack', h('div.small.muted', g.note));
          if (g.l && g.l.disabled) body.appendChild(callout('warn', 'alert', t('c.listener.disabled')));
          body.appendChild(UI.table([
            { label: '#', render: orderCell },
            { label: t('c.col.cert'), cls: 'cert-file', render: filesCell },
            { label: t('c.details'), render: detailsCell },
            { label: t('c.state'), render: stateCell },
            { label: t('c.col.status'), render: statusCell },
            { label: '', cls: 'actions', render: actionsCell }
          ], g.rows, { empty: t('c.group.empty') }));
          var addBtn = UI.btn(t('c.add'), 'plus', function () { add(g.owner); }, 'primary sm');
          addBtn.disabled = UI.readOnly();
          return UI.card(title, body, addBtn);
        }
        // generatedCard lists the listeners automatic HTTPS makes as the listeners they are: their names, addresses,
        // what each serves, the names ACME obtains certificates for, and the page that configures their ports and
        // redirects. / generatedCard 把自动 HTTPS 生成的监听当作监听本身列出：名称、地址、各提供什么、ACME 为其获取证书的
        // 名称，以及配置其端口与重定向的页面。
        function generatedCard() {
          var autos = autoListeners();
          if (!autos.length) return null;
          var rows = autos.map(function (l) {
            var https = l.name === 'https';
            var body = h('div.stack', { style: { gap: '4px' } },
              h('div.row', h('b', l.name), ' ', h('code.small', l.address || ''), ' ', UI.badge(t('cf.c.type.auto'), 'info')),
              h('div.small', https ? t('c.gen.https') : t('c.gen.http')));
            var names = l.acme || [];
            if (https && names.length) {
              var chips = names.slice(0, 6).map(function (n) { return UI.badge(n); });
              if (names.length > 6) {
                var more = UI.badge('+' + (names.length - 6), '');
                more.title = names.slice(6).join(', ');
                chips.push(more);
              }
              body.appendChild(h('div.row', { style: { gap: '4px' } }, [h('span.muted.small', t('c.gen.for'))].concat(chips)));
            }
            body.appendChild(h('div.btn-row', UI.btn(t('c.gen.configure'), 'settings', function () {
              location.hash = '#/gw.tls/auto_https?port=' + (https ? 'https' : 'http');
            }, 'ghost sm')));
            return body;
          });
          return UI.card(t('c.gen.title'), h('div.stack', h('div.small.muted', t('c.gen.note')), rows));
        }
        function configuredContent() {
          var out = h('div.stack');
          var gen = generatedCard();
          if (gen) out.appendChild(gen);
          if (!tlsListeners().length && read.at && !autoTLSListeners().length) out.appendChild(callout(null, 'info', t('c.group.none')));
          if (port && !listenerOf(port) && !read.listeners[port]) out.appendChild(callout('warn', 'alert', t('c.noport', { port: port })));
          groups().forEach(function (g) { out.appendChild(groupCard(g)); });
          return out;
        }

        // ---- changes, all in the draft / 修改，全部写入草稿 ----
        function toggle(r, on) {
          r.cc.disabled = !on;
          C.changed();
          UI.toast(t(on ? 'c.on.done' : 'c.off.done'));
          C.redraw();
        }
        function move(r, dir) {
          if (UI.readOnly()) return;
          var arr = r.g.arr, j = r.ci + dir;
          if (j < 0 || j >= arr.length) return;
          var x = arr[r.ci];
          arr[r.ci] = arr[j];
          arr[j] = x;
          C.changed();
          UI.toast(t('c.order.done'));
          C.redraw();
        }
        function del(r) {
          if (UI.readOnly()) return;
          UI.confirm(t('c.del.q', { file: r.cc.cert_file || '—', where: r.g.label }), t('delete'), true).then(function (ok) {
            if (!ok) return;
            var arr = r.g.arr, i = arr.indexOf(r.cc);
            if (i >= 0) arr.splice(i, 1);
            C.changed();
            UI.toast(t('c.del.done'));
            C.redraw();
          });
        }
        function add(owner) {
          if (UI.readOnly()) return;
          var f = certForm(owner, null);
          UI.modal({
            title: t('c.add.title'), wide: true,
            body: h('div.stack', callout(null, 'info', t('c.add.note')), f.body),
            actions: [{ label: t('cancel') }, { label: t('c.add'), kind: 'primary', onclick: function () {
              var v = f.read();
              if (!v) { UI.toast(t('c.need.files'), 'error'); return false; }
              var dup = f.duplicate(v);
              if (dup) { UI.toast(t('c.form.dup', { where: dup }), 'error'); return false; }
              if (v.owner < 0) {
                C.draft.certificates = C.draft.certificates || [];
                C.draft.certificates.push({ cert_file: v.cert_file, key_file: v.key_file });
              } else {
                var l = (C.draft.listeners || [])[v.owner];
                if (!l) { UI.toast(t('c.noport', { port: v.owner }), 'error'); return false; }
                l.tls = l.tls || {};
                l.tls.certificates = l.tls.certificates || [];
                l.tls.certificates.push({ cert_file: v.cert_file, key_file: v.key_file });
              }
              C.changed();
              UI.toast(t('c.add.done'));
              C.redraw();
              loadInspect();
            } }]
          });
        }
        function editCert(r) {
          if (UI.readOnly()) return;
          var f = certForm(r.owner, r);
          UI.modal({
            title: t('c.edit.title'), wide: true,
            body: h('div.stack', callout(null, 'info', t('c.edit.note')), f.body),
            actions: [{ label: t('cancel') }, { label: t('save'), kind: 'primary', onclick: function () {
              var v = f.read();
              if (!v) { UI.toast(t('c.need.files'), 'error'); return false; }
              var dup = f.duplicate(v);
              if (dup) { UI.toast(t('c.form.dup', { where: dup }), 'error'); return false; }
              if (v.owner === r.owner) {
                r.cc.cert_file = v.cert_file;
                r.cc.key_file = v.key_file;
              } else {
                var i = r.g.arr.indexOf(r.cc);
                if (i >= 0) r.g.arr.splice(i, 1);
                var target;
                if (v.owner < 0) {
                  C.draft.certificates = C.draft.certificates || [];
                  target = C.draft.certificates;
                } else {
                  var l = (C.draft.listeners || [])[v.owner];
                  if (!l) { UI.toast(t('c.noport', { port: v.owner }), 'error'); return false; }
                  l.tls = l.tls || {};
                  l.tls.certificates = l.tls.certificates || [];
                  target = l.tls.certificates;
                }
                r.cc.cert_file = v.cert_file;
                r.cc.key_file = v.key_file;
                target.push(r.cc);
              }
              C.changed();
              UI.toast(t(v.owner === r.owner ? 'c.edit.done' : 'c.move.done', { where: whereOf(v.owner) }));
              C.redraw();
              loadInspect();
            } }]
          });
        }
        // certForm is the add and edit form: the listener that serves the certificate, its files, a check of them
        // that says what they hold or why they do not load, and the duplicate in the same list it finds.
        // certForm 即添加与编辑表单：提供证书的监听、其文件、说明文件内容或无法加载原因的检查，以及同一列表中发现的重复项。
        function certForm(owner, row) {
          var ls = C.draft.listeners || [];
          var opts = [h('option', { value: '-1', selected: owner < 0 }, t('c.source.file.all'))].concat(ls.map(function (l, i) {
            var label = ((l && (l.name || '#' + (i + 1))) || ('#' + (i + 1))) + (l && l.address ? ' · ' + l.address : '') +
              (l && l.disabled ? ' (' + t('c.off') + ')' : '');
            return h('option', { value: String(i), selected: String(i) === String(owner) }, label);
          }));
          var sel = h('select.select', opts);
          var cert = h('input.input', { value: (row && row.cc.cert_file) || '', placeholder: '/etc/fit/example.com.pem', spellcheck: 'false' });
          var key = h('input.input', { value: (row && row.cc.key_file) || '', placeholder: '/etc/fit/example.com.key', spellcheck: 'false' });
          var uid = 'cert-paths-' + (certForm.seq = (certForm.seq || 0) + 1);
          var known = {};
          allRows().forEach(function (r) { if (r.cc.cert_file) known[r.cc.cert_file] = 1; });
          cert.setAttribute('list', uid);
          var dl = h('datalist#' + uid, Object.keys(known).map(function (p) { return h('option', { value: p }); }));
          var noteBox = h('div'), resBox = h('div');
          var checkBtn = UI.btn(t('c.form.check'), 'check', function () { check(); }, 'ghost sm');

          function read() {
            var cf = cert.value.trim(), kf = key.value.trim();
            if (!cf || !kf) return null;
            return { owner: sel.value === '-1' ? -1 : +sel.value, cert_file: cf, key_file: kf };
          }
          function targetArray(o) {
            if (o < 0) return C.draft.certificates || [];
            var l = ls[o];
            return (l && l.tls && l.tls.certificates) || [];
          }
          function duplicate(v) {
            var arr = targetArray(v.owner);
            for (var i = 0; i < arr.length; i++) {
              var cc = arr[i];
              if (row && cc === row.cc) continue;
              if (cc.cert_file === v.cert_file && cc.key_file === v.key_file) return whereOf(v.owner);
            }
            return null;
          }
          function listenerNote() {
            var o = sel.value === '-1' ? -1 : +sel.value, l = o < 0 ? null : ls[o];
            UI.mount(noteBox, l && l.disabled ? callout('warn', 'alert', t('c.form.disabled.listener', { name: l.name || '#' + (o + 1) })) : null);
          }
          function show(d) {
            var line = [t('c.details.names'), h('div.row', (d.names || []).map(function (n) { return UI.badge(n); }))];
            UI.mount(resBox, h('div.stack',
              callout('ok', 'check', t('c.check.done')),
              UI.kv([
                line,
                [t('c.details.issuer'), d.issuer || '—'],
                [t('c.details.until'), h('span', UI.fmtTime(Date.parse(d.not_after) / 1000), ' ', expiry(d.not_after))],
                [t('c.details.key'), d.key_type || '—'],
                [t('c.details.chain'), String(d.chain || 0)],
                [t('c.details.fingerprint'), h('code.small', d.fingerprint || '—')]
              ]),
              d.not_after && days(d.not_after) < 0 ? callout('danger', 'alert', t('c.form.expired')) : null));
          }
          function check() {
            var v = read();
            if (!v) { UI.toast(t('c.form.need'), 'error'); return Promise.resolve(); }
            UI.mount(resBox, h('div.muted.small', t('c.check.checking')));
            return UI.busy(checkBtn, UI.api('GET', inspectPath([v])).then(function (ans) {
              var r = ans && ans.certificates && ans.certificates[0];
              if (!r || r.error) {
                UI.mount(resBox, callout('danger', 'alert', t('c.check.err', { e: (r && r.error) || '?' })));
                return;
              }
              show(r.details || {});
            }).catch(function (e) {
              UI.mount(resBox, callout('danger', 'alert', t('c.check.err', { e: e.message || String(e) })));
            }));
          }
          sel.onchange = listenerNote;
          listenerNote();
          if (row && row.cc.cert_file && row.cc.key_file) check();
          return {
            body: h('div.stack',
              h('div.form', UI.field(t('c.listener'), sel), UI.field(t('c.certfile'), cert, t('c.form.hint.cert')),
                UI.field(t('c.keyfile'), key, t('c.form.hint.key')), dl),
              h('div.btn-row', checkBtn), noteBox, resBox),
            read: read, duplicate: duplicate
          };
        }
        function checkOne(cc) {
          if (!cc.cert_file || !cc.key_file) return Promise.resolve();
          return UI.api('GET', inspectPath([{ cert_file: cc.cert_file, key_file: cc.key_file }])).then(function (ans) {
            var r = ans && ans.certificates && ans.certificates[0];
            if (r) insp.byKey[keyOf(r)] = r;
            insp.err = null;
            insp.at = Date.now();
            paint();
          });
        }

        // ---- reading the files and the running config / 读取文件与运行中的配置 ----
        function inspectPath(pairs) {
          return '/api/tls/inspect?' + pairs.map(function (p) {
            return 'cert_file=' + encodeURIComponent(p.cert_file || '') + '&key_file=' + encodeURIComponent(p.key_file || '');
          }).join('&');
        }
        function pairsToCheck() {
          var seen = {}, out = [];
          allRows().forEach(function (r) {
            var cc = r.cc || {};
            if (!cc.cert_file || !cc.key_file) return;
            var k = keyOf(cc);
            if (seen[k]) return;
            seen[k] = 1;
            out.push({ cert_file: cc.cert_file, key_file: cc.key_file });
          });
          return out;
        }
        function loadInspect() {
          var ps = pairsToCheck();
          insp.busy = true;
          insp.err = null;
          if (!ps.length) { insp.busy = false; insp.at = Date.now(); paint(); return Promise.resolve(); }
          // Chunks keep each request's URL well inside the server's header
          // bound, whatever the paths' lengths. / 按 URL 长度分块，使请求 URL 远小于服务端的请求头上限。
          var chunks = [], cur = [], size = 0;
          ps.forEach(function (p) {
            var add = 40 + encodeURIComponent(p.cert_file).length + encodeURIComponent(p.key_file).length;
            if (cur.length && size + add > 6000) { chunks.push(cur); cur = []; size = 0; }
            cur.push(p);
            size += add;
          });
          if (cur.length) chunks.push(cur);
          paint();
          return Promise.all(chunks.map(function (chunk) { return UI.api('GET', inspectPath(chunk)); })).then(function (answers) {
            var map = {};
            answers.forEach(function (ans) {
              ((ans && ans.certificates) || []).forEach(function (r) { map[keyOf(r)] = r; });
            });
            insp.byKey = map;
            insp.at = Date.now();
          }).catch(function (e) {
            insp.err = e && e.message ? e.message : String(e);
          }).then(function () { insp.busy = false; paint(); });
        }
        function loadServed() {
          read.busy = true;
          paint();
          return UI.api('GET', '/api/status').then(function (st) {
            var byName = {};
            (st.listeners || []).forEach(function (l) { byName[l.name] = l; });
            read.listeners = byName;
            read.all = st.certificates || [];
            read.at = Date.now();
            read.err = null;
          }).catch(function (e) {
            read.err = e && e.message ? e.message : String(e);
          }).then(function () { read.busy = false; paint(); });
        }
        function refresh() { return Promise.all([loadServed(), loadInspect()]); }
        function portOwner() {
          if (!port) return -1;
          var ls = C.draft.listeners || [];
          for (var i = 0; i < ls.length; i++) if (ls[i] && ls[i].name === port) return i;
          return -1;
        }

        function summaryContent() {
          var sc = servedCounts(), cc = configCounts(), problems = sc.expired + brokenCount();
          var parts = [h('div.grid.grid--4',
            UI.stat('shield', t('c.sum.served'), String(sc.total), t('c.sum.served.sub', { n: sc.listeners }), sc.total ? 'ok' : ''),
            UI.stat('key', t('c.sum.configured'), String(cc.total), t('c.sum.configured.sub', { n: cc.enabled, m: cc.disabled }), ''),
            UI.stat('alert', t('c.sum.expiring'), String(sc.soon), sc.expired ? t('c.sum.expiring.sub', { n: sc.expired }) : '',
              sc.expired ? 'danger' : sc.soon ? 'warn' : 'ok'),
            UI.stat('zap', t('c.sum.problems'), String(problems), t('c.sum.problems.sub'), problems ? 'danger' : 'ok'))];
          parts.push(h('div.small.muted', read.busy || !read.at ? t('c.sum.reading') : t('c.sum.read', { time: UI.fmtTime(read.at / 1000) })));
          if (C.dirty) parts.push(callout('warn', 'alert', t('c.sum.dirty')));
          if (read.err) parts.push(callout('danger', 'alert', t('c.sum.read.err', { e: read.err })));
          if (insp.err) parts.push(callout('warn', 'alert', t('c.sum.inspect.err', { e: insp.err })));
          if (sc.expired) parts.push(callout('danger', 'alert', t('c.sum.expired', { n: sc.expired, list: dueList(true) })));
          else if (sc.soon) parts.push(callout('warn', 'alert', t('c.sum.soon', { n: sc.soon, list: dueList(false) })));
          var checkAll = UI.btn(t('c.check.all'), 'check', function () {
            if (!allRows().length) { UI.toast(t('c.check.none')); return; }
            UI.busy(checkAll, loadInspect()).then(function () {
              var bad = brokenCount();
              UI.toast(t('c.check.all.done', { n: allRows().length, bad: bad }), bad ? 'error' : '');
            }).catch(UI.fail);
          }, 'ghost sm');
          var refreshBtn = UI.btn(t('refresh'), 'refresh', function () { UI.busy(refreshBtn, refresh()).catch(UI.fail); }, 'ghost sm');
          var addBtn = UI.btn(t('c.add'), 'plus', function () { add(portOwner()); }, 'primary sm');
          checkAll.disabled = refreshBtn.disabled = addBtn.disabled = UI.readOnly();
          return UI.card(t('c.overview'), h('div.stack', parts), h('div.btn-row', checkAll, refreshBtn, addBtn));
        }

        function tlsCard() {
          var rows = [];
          (C.draft.listeners || []).forEach(function (l, i) {
            if (!l || !l.tls) return;
            if (port && l.name !== port) return;
            rows.push({ l: l, i: i });
          });
          if (!rows.length) {
            if (!read.at && read.err) return UI.card(t('c.tls'), h('div.stack', h('div.small.muted', t('c.tls.note')),
              callout('danger', 'alert', t('c.sum.read.err', { e: read.err }))));
            if (!read.at) return UI.card(t('c.tls'), h('div.stack', h('div.small.muted', t('c.tls.note')),
              h('div.muted.small', t('c.sum.reading'))));
            // A generated HTTPS listener is described by the card above, with the page that configures it; it has no
            // per-listener tls form in the config. / 生成的 HTTPS 监听由上方的卡片描述，并链接到配置它的页面；
            // 它没有可编辑的每监听 tls 表单。
            if (autoTLSListeners().length) return null;
            return UI.card(t('c.tls'), h('div.stack', h('div.small.muted', t('c.tls.note')),
              UI.empty(port ? t('c.tls.port.none', { port: port }) : t('c.nolisteners'))));
          }
          return UI.card(t('c.tls'), h('div.stack', h('div.small.muted', t('c.tls.note')), rows.map(function (x) {
            return h('details.stack', h('summary', h('b', x.l.name || ('#' + (x.i + 1))), ' ', h('code.small', x.l.address || '')),
              C.subsection('listeners[' + x.i + '].tls', { noDoc: x.i > 0, omit: ['certificates'] }));
          })));
        }

        function paint() {
          if (!boxes.summary || !document.body.contains(boxes.summary)) return;
          UI.mount(boxes.summary, summaryContent());
          UI.mount(boxes.served, servedContent());
          UI.mount(boxes.configured, configuredContent());
          // The TLS settings card has forms while a listener writes tls: it is drawn once, so that a status refresh
          // does not lose what is typed in them. With none, it is only the note about which listener serves the
          // certificates, and follows the status. / 有监听写 tls 时 TLS 设置卡片只绘制一次，状态刷新不会丢失输入；
          // 没有时它只是说明哪个监听提供证书的提示，随状态重绘。
          if (boxes.tls && (!tlsListeners().length || !boxes.tls.firstChild)) UI.mount(boxes.tls, tlsCard());
        }
        function render(body) {
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('c.note')));
          if (port) body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('c.port', { port: port }), ' ',
            t('c.port.note'), ' ', h('a', { href: '#/gw.tls/certs' }, t('r.all'))));
          boxes.summary = h('div');
          boxes.served = h('div');
          boxes.configured = h('div');
          boxes.tls = h('div');
          body.appendChild(boxes.summary);
          body.appendChild(boxes.served);
          body.appendChild(boxes.configured);
          body.appendChild(boxes.tls);
          paint();
        }
        function start() {
          if (started || !boxes.summary || !document.body.contains(boxes.summary)) return;
          started = true;
          refresh();
          UI.every(30000, function () {
            if (document.body.contains(boxes.summary)) loadServed();
          });
          // A save, discard, rollback or reload reads the draft again and dispatches fit:config; the served
          // certificates and the files' details are read again too, so that Save and apply shows them at once.
          // 保存、放弃、回滚或重新读取配置都会发出 fit:config；届时重读所服务的证书与文件详情，使“保存并应用”后立即看到结果。
          function onConfig() {
            if (!document.body.contains(boxes.summary)) { window.removeEventListener('fit:config', onConfig); return; }
            refresh();
          }
          window.addEventListener('fit:config', onConfig);
        }
        edit(UI, sh, 'certs', port ? t('s.certs') + ' · ' + port : t('s.certs'), render,
          { members: ['listeners', 'certificates'], rawNote: t('c.raw.note') }).then(start);
      }
      // autoHTTPS is the Automatic HTTPS page: the whole member, or with ?port=http|https the part of it that makes that
      // listener — HTTP :80, the redirect, or HTTPS :443. / autoHTTPS 即自动 HTTPS 页：整个成员；带 ?port=http|https 时只
      // 显示生成该监听的那部分——HTTP :80 的重定向，或 HTTPS :443。
      function autoHTTPS() {
        var port = FitConfig.with(UI).pagePort();
        var part = port === 'http' ? ['http_port', 'disable_redirects'] : port === 'https' ? ['https_port', 'disable'] : null;
        edit(UI, sh, 'auto_https', t('s.auto_https') + (part ? ' · ' + port : ''), function (body) {
          var C = FitConfig.with(UI);
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('c.auto.note')));
          if (part) {
            body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('c.auto.port', { port: port }), ' ',
              h('a', { href: '#/gw.tls/auto_https' }, t('r.all'))));
            body.appendChild(C.section('auto_https', { only: part }));
          } else {
            body.appendChild(C.section('auto_https'));
          }
        }, members(['auto_https']));
      }
      // acmeCAs are the CAs the ACME page offers: Let's Encrypt, the default, whose directory is left out; ZeroSSL, whose
      // registration needs external_account_binding, which choosing it sets; and a custom one whose directory is typed in
      // acme.directory, which stays editable, so a CA of one's own, Let's Encrypt's staging CA among them, is just a URL.
      // acmeCAs 是 ACME 页提供的 CA：Let's Encrypt（默认，不写其 directory）、注册需要 external_account_binding 的
      // ZeroSSL，以及自定义项，其 directory 在仍可编辑的 acme.directory 中手输，因此自己的 CA（包括 Let's Encrypt 的
      // staging）都只是填一个 URL。
      var acmeCAs = [
        { id: 'letsencrypt', label: 'ca.le', directory: 'https://acme-v02.api.letsencrypt.org/directory', def: true },
        { id: 'zerossl', label: 'ca.zerossl', directory: 'https://acme.zerossl.com/v2/DV90', eab: true },
        { id: 'custom', label: 'ca.custom', note: 'ca.custom.note' }
      ];
      // acmePick is the page's own choice where the directory cannot tell: custom picked before a directory is typed, so
      // that clearing a preset's URL does not make the picker fall back to Let's Encrypt, the empty directory's default.
      // acmePick 是页面自己的选择，用于 directory 无法表达的情况：选了自定义但还没输入 directory 时，清掉预设的 URL 不会让
      // 选择器退回“空 directory 即默认 Let's Encrypt”。
      var acmePick = '';
      // acmeCA is the entry acme.directory names: Let's Encrypt when it is left out, or custom when that was picked and no
      // directory is typed yet; the preset whose directory is written; and custom for any other URL.
      // acmeCA 返回 acme.directory 对应的项：未写时为 Let's Encrypt（已选自定义且尚未输入时则为自定义）；写了某个预设的
      // directory 时为该预设；其他 URL 一律为自定义。
      function acmeCA(dir) {
        dir = dir || '';
        if (!dir) return acmeCAOf(acmePick === 'custom' ? 'custom' : 'letsencrypt');
        for (var i = 0; i < acmeCAs.length; i++) if (acmeCAs[i].directory === dir) return acmeCAs[i];
        return acmeCAOf('custom');
      }
      function acmeCAOf(id) {
        return acmeCAs.filter(function (x) { return x.id === id; })[0];
      }
      function acmePresetDirectory(dir) {
        return acmeCAs.some(function (x) { return x.directory && x.directory === dir; });
      }
      // caCard picks the CA: choosing one writes its directory (Let's Encrypt's left out, as the default) and scrolls to
      // acme.directory for a custom one, whose preset URL goes so that a new one is typed; choosing ZeroSSL sets
      // external_account_binding and explains where its values come from. Ask AI asks the tls-acme skill which CA to use.
      // caCard 选择 CA：选中一项会写入其 directory（Let's Encrypt 不写，即默认），自定义则清掉预设的 URL 并滚动到
      // acme.directory 以便手输；选 ZeroSSL 会设置 external_account_binding 并说明其值的来源。问 AI 由 tls-acme 技能
      // 回答该用哪个 CA。
      function caCard(C) {
        var draft = C.draft || {};
        var dir = (draft.acme && draft.acme.directory) || '';
        var cur = acmeCA(dir);
        var sel = h('select.select', { 'aria-label': t('ca.title') }, acmeCAs.map(function (ca) {
          return h('option', { value: ca.id, selected: ca.id === cur.id }, t(ca.label));
        }));
        sel.addEventListener('change', function () {
          var ca = acmeCAOf(sel.value);
          draft.acme = draft.acme || {};
          var now = draft.acme.directory || '';
          if (ca.id === 'custom') {
            acmePick = 'custom';
            if (!now || acmePresetDirectory(now)) delete draft.acme.directory;
          } else {
            acmePick = '';
            if (ca.def) delete draft.acme.directory;
            else draft.acme.directory = ca.directory;
          }
          if (ca.eab && !draft.acme.external_account_binding) draft.acme.external_account_binding = { kid: '', hmac_key: '' };
          C.changed();
          C.reveal(ca.id === 'custom' ? 'acme.directory' : 'acme.external_account_binding');
        });
        var notes = [h('div.muted.small', t('ca.note'))];
        if (cur.note) notes.push(h('div.callout', UI.icon('info'), ' ', t(cur.note)));
        if (cur.eab) {
          var set = !!(draft.acme && draft.acme.external_account_binding);
          notes.push(h('div.callout.callout--warn', UI.icon('key'), ' ', t('ca.zerossl.eab'), ' ',
            h('a', { href: 'https://app.zerossl.com/developer', target: '_blank', rel: 'noopener' }, t('ca.zerossl.link')),
            set ? h('div.small.muted', t('ca.zerossl.added')) : h('div.btn-row', UI.btn(t('ca.zerossl.add'), 'plus', function () {
              draft.acme = draft.acme || {};
              draft.acme.external_account_binding = { kid: '', hmac_key: '' };
              C.changed();
              C.reveal('acme.external_account_binding');
            }))));
        }
        var ask = askOf(function () {
          return { skill: 'tls-acme', message: t('ca.ask'),
            selection: { ca: cur.id, directory: dir, external_account_binding: !!(draft.acme && draft.acme.external_account_binding) } };
        });
        return UI.card(t('ca.title'), h('div.form', UI.field(t('ca.pick'), sel), h('div.stack', notes)), ask ? h('div.btn-row', ask) : null);
      }
      // acmeWatched keeps the picker in step with the person's own choice: a directory typed in acme.directory selects
      // Custom (or the preset it names), and a config read again, after Save and apply or a reload, forgets acmePick.
      // acmeWatched 让选择器跟随用户自己的选择：在 acme.directory 中输入的 directory 选中“自定义”（或它对应的预设），
      // 保存并应用或重新读取配置后则忘掉 acmePick。
      var acmeWatched = false;
      function watchCA() {
        if (acmeWatched) return;
        acmeWatched = true;
        window.addEventListener('fit:config', function () { acmePick = ''; });
      }
      // caSync makes a directory typed in the page move the picker with it, without a redraw per keystroke.
      // caSync 让页面中手输的 directory 同步移动选择器，而不必每敲一个键就重绘。
      function caSync(body, card) {
        var input = body.querySelector('[data-path="acme.directory"] .cf-ctl input');
        var sel = card.querySelector('select');
        if (!input || !sel) return;
        input.addEventListener('input', function () {
          var v = input.value.trim();
          acmePick = '';
          sel.value = acmeCA(v).id;
        });
      }
      function acme() {
        var port = FitConfig.with(UI).pagePort();
        watchCA();
        acmePick = '';
        edit(UI, sh, 'acme', t('s.acme') + (port ? ' · ' + port : ''), function (body) {
          var C = FitConfig.with(UI);
          if (port) body.appendChild(h('div.callout', UI.icon('listen'), ' ', t('c.acme.port', { port: port }), ' ',
            h('a', { href: '#/gw.tls/acme' }, t('r.all'))));
          var card = caCard(C);
          body.appendChild(card);
          body.appendChild(C.section('acme'));
          caSync(body, card);
        }, members(['acme']));
      }
      return { routes: { 'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.tls'); },
        'certs': certs, 'auto_https': autoHTTPS, 'acme': acme } };
    }
  });


  // ---- Cache / 缓存 ----
  WB.module({
    id: 'gw.cache', server: 'admin', group: 'gateway', order: 7, icon: 'disk', label: 'm.cache', words: WORDS,
    nav: [FitFeatureOverview.nav(), { id: 'general', icon: 'settings', label: 's.cache.general' }, { id: 'zones', icon: 'disk', label: 's.zones' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      function bytes(n) { return n == null ? '—' : n < 1024 ? n + ' B' : n < 1048576 ? (n / 1024).toFixed(1) + ' KiB' : UI.fmtMB(n / 1048576); }
      function purge(req) {
        return UI.api('POST', '/api/cache/purge', req).then(function (r) { UI.toast(t('z.purged', { n: (r && r.purged) || 0 })); });
      }
      function zones() {
        var el = sh.page('zones', t('s.zones'));
        var box = h('div'), zoneSel = h('select.select.select--sm', h('option', { value: '' }, t('z.anyzone')));
        var urls = h('textarea.textarea.textarea--code', { rows: 4, spellcheck: 'false', placeholder: 'https://example.com/page' });
        var tags = h('textarea.textarea.textarea--code', { rows: 3, spellcheck: 'false' });
        var all = h('input', { type: 'checkbox' });
        var go = UI.btn(t('z.purge'), 'trash', function () {
          var lines = function (ta) { return ta.value.split('\n').map(function (x) { return x.trim(); }).filter(Boolean); };
          var req = { zone: zoneSel.value, urls: lines(urls), tags: lines(tags), all: all.checked };
          if (!req.urls.length && !req.tags.length && !req.all) { UI.toast(t('z.need'), 'error'); return; }
          (req.all ? UI.confirm(t('z.all.q', { zone: req.zone || t('z.every') }), t('z.purge'), true) : Promise.resolve(true)).then(function (ok) {
            if (ok) UI.busy(go, purge(req).then(load)).catch(UI.fail);
          });
        }, 'danger');
        var zonesCard = UI.card(t('s.zones'), box, UI.btn(t('refresh'), 'refresh', function () { load(); }, 'ghost sm'), true);
        var purgeCard = UI.card(t('z.purge'), h('div.form', UI.field(t('z.zone'), zoneSel), UI.field(t('z.urls'), urls), UI.field(t('z.tags'), tags),
          h('label.check', all, h('span', t('z.all'))), h('div.btn-row', go)));
        // The routes with the cache middleware are edited here too (I245). / 带 cache 中间件的路由也在此编辑（I245）。
        var C = FitConfig.with(UI);
        places(C);
        C.page(el, sh, function (body) {
          body.appendChild(zonesCard);
          body.appendChild(purgeCard);
          body.appendChild(UI.card(t('z.routes'), h('div.stack', h('div.muted.small', t('z.routes.note')), C.routes({
            key: 'cache', filter: isCached, addLabel: t('r.add'), empty: t('z.routes.none'),
            make: function () {
              var ups = C.draft.upstreams || [];
              return { handler: { module: 'proxy', params: ups.length && ups[0].name ? { upstream: ups[0].name } : {} },
                middleware: [{ module: 'cache', params: { zone: 'default' } }] };
            },
            chips: function (r) { return routeChips(UI, r); }
          })), null, true));
        }, { members: ['routes'], rawNote: t('r.raw.note') });
        function load() {
          return UI.api('GET', '/api/cache').then(function (zs) {
            zs = zs || [];
            var cur = zoneSel.value;
            UI.mount(zoneSel, h('option', { value: '' }, t('z.anyzone')), zs.map(function (z) { return h('option', { value: z.zone, selected: z.zone === cur }, z.zone); }));
            UI.mount(box, UI.table([
              { label: t('z.zone'), render: function (z) { return h('b', z.zone); } },
              { label: t('z.keys'), cls: 'num', render: function (z) { return z.keys; } },
              { label: t('z.bytes'), cls: 'num', render: function (z) { return bytes(z.bytes); } },
              { label: t('z.disk'), cls: 'num', render: function (z) { return z.disk_entries || '—'; } },
              { label: t('z.diskbytes'), cls: 'num', render: function (z) { return z.disk_bytes ? bytes(z.disk_bytes) : '—'; } },
              { label: t('z.path'), render: function (z) { return z.disk_path ? h('code.small', z.disk_path) : '—'; } },
              { label: '', cls: 'actions', render: function (z) {
                var b = UI.btn(t('z.purgeall'), 'trash', function () {
                  UI.confirm(t('z.all.q', { zone: z.zone }), t('z.purge'), true).then(function (ok) {
                    if (ok) UI.busy(b, purge({ zone: z.zone, all: true }).then(load)).catch(UI.fail);
                  });
                }, 'ghost sm');
                return b;
              } }
            ], zs, { empty: t('z.none') }));
          }).catch(UI.fail);
        }
        load();
        UI.every(5000, load);
      }
      // general edits the cache member: the defaults of every zone (max_size, default_ttl and lru), which the cache
      // middleware's own params fill in. / general 编辑配置的 cache 成员：各缓存区的默认值（max_size、default_ttl 与 lru），
      // 缓存中间件未写的参数取它。
      function general() {
        edit(UI, sh, 'general', t('s.cache.general'), function (body) {
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('s.cache.general.note')));
          body.appendChild(FitConfig.with(UI).section('cache', { noDoc: true }));
        }, members(['cache']));
      }
      return { routes: { 'overview': function () { FitFeatureOverview.render(UI, sh, 'gw.cache'); },
        'general': general, 'zones': zones } };
    }
  });

  // ---- System: General config, the config's members and the pages about the config / 系统：通用配置，配置的各成员及关于配置的页面 ----
  // LINKS are pages of their own modules, linked here in this order: JSON, the consistency check and the config history
  // below the config's sources, then Import / Export, the other members, and the logs. Those modules are hidden: their
  // pages are reached here, their URLs unchanged. / LINKS 是各自模块的页面，按此顺序链接到这里：配置来源下方的 JSON、一致性
  // 检查与配置历史，然后是导入/导出、其他成员与日志。那些模块是 hidden 的：其页面从这里进入，URL 不变。
  var LINKS = [
    { label: 'm.json', href: '#/sys.json/json', icon: 'code' },
    { label: 'm.check', href: '#/sys.check/check', icon: 'check' },
    { label: 'm.versions', href: '#/sys.versions/versions', icon: 'history' },
    { id: 'transfer', icon: 'swap', label: 'cf.ie.page' },
    { id: 'other', icon: 'cube', label: 's.other' },
    { label: 'm.logs', href: '#/sys.logs/logs', icon: 'log' }
  ];
  WB.module({
    id: 'sys.config', server: 'admin', group: 'system', order: 1, icon: 'settings', label: 'm.config', words: WORDS,
    nav: SYS.map(function (s) { return { id: s, icon: SYS_ICONS[s], label: 's.' + s }; }).concat(LINKS),
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      var routes = {};
      SYS.forEach(function (name) {
        routes[name] = function () {
          edit(UI, sh, name, t('s.' + name), function (body) {
            if (ROLES[name]) {
              body.appendChild(h('div.callout.callout--warn', UI.icon('info'), ' ', t('role.note')));
            }
            if (name === 'pprof') body.appendChild(h('div.callout', UI.icon('info'), ' ', t('pprof.note')));
            body.appendChild(FitConfig.with(UI).section(name));
          }, members([name]));
        };
      });
      routes.other = function () {
        edit(UI, sh, 'other', t('s.other'), function (body) {
          var C = FitConfig.with(UI);
          var rest = restMembers(C);
          if (!rest.length) { body.appendChild(UI.empty(t('other.none'))); return; }
          rest.forEach(function (s) { body.appendChild(h('h3', { style: { margin: '8px 0 0' } }, h('code', s))); body.appendChild(C.section(s)); });
        }, { members: function () { return restMembers(FitConfig.with(UI)); } });
      };
      // transfer: the whole config to a file and back; each page with format tabs does the same for its part.
      // transfer：整个配置导出为文件或从文件导入；带格式标签的页面对其部分做同样的事。
      routes.transfer = function () {
        edit(UI, sh, 'transfer', t('cf.ie.page'), function (body) {
          var C = FitConfig.with(UI);
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('cf.ie.page.note')));
          body.appendChild(UI.card(t('cf.ie.export.title', { what: t('cf.ie.whole') }), h('div.stack',
            h('div.small.muted', t('cf.ie.export.note')), h('div.small.muted', t('cf.ie.formats')),
            h('div.btn-row', UI.btn(t('cf.ie.export'), 'download', function () { C.exportDialog([], 'yaml'); }, 'primary')))));
          body.appendChild(UI.card(t('cf.ie.import.title', { what: t('cf.ie.whole') }), h('div.stack',
            h('div.callout.callout--warn', UI.icon('alert'), ' ', t('cf.ie.warn.whole')),
            h('div.btn-row', UI.btn(t('cf.ie.import'), 'upload', function () { C.importDialog([]); }, 'danger')))));
        });
      };
      return { routes: routes };
    }
  });

  // ---- System: the config as JSON / 系统：JSON 配置 ----
  WB.module({
    id: 'sys.json', server: 'admin', group: 'system', order: 2, icon: 'code', label: 'm.json', words: WORDS, hidden: true,
    nav: [{ id: 'json', icon: 'code', label: 'm.json' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      var tab = 'draft';
      function draftTab(body, C) {
        var ta = h('textarea.textarea.textarea--code.cf-raw', { spellcheck: 'false', 'aria-label': t('s.json') });
        var err = h('div.callout.callout--danger', { hidden: true });
        ta.value = C.rawText != null ? C.rawText : JSON.stringify(C.draft, null, 2);
        function parse() {
          try {
            var v = JSON.parse(ta.value);
            if (!v || typeof v !== 'object' || Array.isArray(v)) throw new Error('not an object');
            C.draft = v;
            C.setRaw(ta.value, null);
            err.hidden = true;
          } catch (e) {
            C.setRaw(ta.value, e.message);
            err.textContent = t('j.bad', { e: e.message });
            err.hidden = false;
          }
          C.changed();
        }
        if (C.rawText != null) { try { JSON.parse(ta.value); } catch (e) { err.textContent = t('j.bad', { e: e.message }); err.hidden = false; } }
        ta.addEventListener('input', parse);
        // A .json file dropped on the editor replaces its text, as Open file does. / 拖到编辑器上的 .json 文件替换其文本，同“打开文件”。
        var taWrap = UI.dropOn(h('div', ta), '.json,application/json', function (fl) { fl[0].text().then(function (x) { ta.value = x; parse(); }); }, t('j.drop'));
        var file = h('input', { type: 'file', accept: '.json,application/json', hidden: true, onchange: function () {
          var f = file.files[0];
          if (!f) return;
          f.text().then(function (x) { ta.value = x; parse(); file.value = ''; });
        } });
        var tools = h('div.btn-row', file,
          UI.btn(t('j.format'), 'code', function () { if (C.rawText == null) { ta.value = JSON.stringify(C.draft, null, 2); } }, 'ghost sm'),
          UI.btn(t('copy'), 'copy', function () { UI.copy(ta.value); }, 'ghost sm'),
          UI.btn(t('j.import'), 'upload', function () { file.click(); }, 'ghost sm'),
          UI.btn(t('j.export'), 'download', function () {
            var a = h('a', { href: URL.createObjectURL(new Blob([ta.value], { type: 'application/json' })), download: 'fit-config-' + (C.version || 'draft') + '.json' });
            document.body.appendChild(a); a.click(); a.remove();
            setTimeout(function () { URL.revokeObjectURL(a.href); }, 1000);
          }, 'ghost sm'));
        body.appendChild(h('div.callout', UI.icon('info'), ' ', t('j.note')));
        body.appendChild(UI.card(t('s.json'), h('div.stack', err, taWrap), tools));
      }
      function effectiveTab(body) {
        var box = h('div.stack', h('div.muted', t('loading')));
        body.appendChild(h('div.callout', UI.icon('info'), ' ', t('j.eff.note')));
        body.appendChild(box);
        UI.api('GET', '/api/config/effective').then(function (e) {
          UI.mount(box,
            UI.card(t('j.precedence'), h('div.btn-row', (e.precedence || []).map(function (p, i) { return [i ? h('span.muted', '›') : null, UI.badge(p, i ? '' : 'primary')]; }))),
            UI.card(t('j.sources'), UI.table([
              { label: t('j.path'), render: function (s) { return h('code.small', s.path); } },
              { label: t('j.source'), render: function (s) { return UI.badge(s.source); } },
              { label: '', render: function (s) { return s.from ? h('code.small.muted', s.from) : ''; } }
            ], e.sources || []), null, true),
            UI.card(t('j.effective') + ' · ' + t('v.version') + ' ' + e.version, h('pre.cf-pre', JSON.stringify(e.config, null, 2)),
              UI.btn(t('copy'), 'copy', function () { UI.copy(JSON.stringify(e.config, null, 2)); }, 'ghost sm')));
        }).catch(function (e) { UI.mount(box, h('div.callout.callout--danger', e.message)); });
      }
      return {
        routes: {
          'json': function () {
            edit(UI, sh, 'json', t('s.json'), function (body) {
              var C = FitConfig.with(UI);
              body.appendChild(UI.tabs([['draft', t('j.draft')], ['effective', t('j.effective')]], tab, function (k) { tab = k; C.redraw(); }));
              if (tab === 'draft') draftTab(body, C); else effectiveTab(body);
            });
          }
        }
      };
    }
  });

  // ---- System: the config's history / 系统：配置历史 ----
  WB.module({
    id: 'sys.versions', server: 'admin', group: 'system', order: 3, icon: 'history', label: 'm.versions', words: WORDS, hidden: true,
    nav: [{ id: 'versions', icon: 'history', label: 'm.versions' }],
    setup: function (UI, sh) {
      var h = UI.h, t = UI.t;
      function bytes(n) { return n < 1024 ? n + ' B' : (n / 1024).toFixed(1) + ' KiB'; }
      // label names a version as the table, the dialog and the prompts do: v<number>-<hash>. / 版本名与表格、对话框与提示一致。
      function label(v) { return FitConfig.versionLabel(v); }
      function rollback(ver, after) {
        var C = FitConfig.with(UI), n = ver.version, shown = label(ver);
        return (C.dirty ? UI.confirm(t('v.dirty.q'), t('v.rollback'), true) : Promise.resolve(true)).then(function (ok) {
          if (!ok) return false;
          // The person confirms what the rollback changes, listed against the running config. / 用户确认回滚相对运行中配置的变更。
          return Promise.all([UI.api('GET', '/api/versions/' + encodeURIComponent(n)), UI.api('GET', '/api/config')]).then(function (r) {
            return UI.review({ what: t('v.review', { v: shown }), before: r[1], after: r[0] });
          });
        }).then(function (ok) {
          if (!ok) return false;
          return C.rollback(n).then(function (res) { UI.toast(t('v.done', { v: shown, new: label(res) })); if (after) after(); });
        });
      }
      function view(ver, running, after) {
        UI.raw('GET', '/api/versions/' + encodeURIComponent(ver.version)).then(function (r) {
          return r.text().then(function (x) {
            if (!r.ok) { var j = {}; try { j = JSON.parse(x); } catch (e) { /* text / 文本 */ } throw new Error(j.error || r.status + ' ' + r.statusText); }
            var pretty = x;
            try { pretty = JSON.stringify(JSON.parse(x), null, 2); } catch (e) { /* as written / 原样 */ }
            var actions = [{ label: t('copy'), onclick: function () { UI.copy(pretty); return false; } }];
            if (!running) actions.push({ label: t('v.rollback'), kind: 'danger', onclick: function () { return rollback(ver, after); } });
            actions.push({ label: t('close') });
            UI.modal({ title: t('v.title', { v: label(ver) }), wide: true, body: h('pre.cf-pre', pretty), actions: actions });
          });
        }).catch(UI.fail);
      }
      function page() {
        var el = sh.page('versions', t('s.versions'));
        var C = FitConfig.with(UI);
        places(C);
        C.page(el, sh, function (body) {
          var box = h('div', h('div.muted', t('loading')));
          body.appendChild(h('div.callout', UI.icon('info'), ' ', t('v.note')));
          body.appendChild(UI.card(t('s.versions'), box, UI.btn(t('refresh'), 'refresh', function () { load(); }, 'ghost sm'), true));
          function load() {
            UI.api('GET', '/api/versions').then(function (vs) {
              var list = (vs.versions || []).slice().reverse();
              UI.mount(box, UI.table([
                { label: t('v.version'), render: function (v) { return h('span', h('b', label(v)), v.version === vs.current ? [' ', UI.badge(t('v.running'), 'ok', true)] : null); } },
                { label: t('v.applied'), render: function (v) { var s = Date.parse(v.applied) / 1000; return h('span', UI.fmtTime(s), ' ', h('span.muted.small', UI.ago(s))); } },
                { label: t('v.source'), render: function (v) { return UI.badge(v.source); } },
                { label: t('v.size'), cls: 'num', render: function (v) { return bytes(v.bytes); } },
                { label: t('v.etag'), render: function (v) { return h('code.small', v.etag); } },
                { label: '', cls: 'actions', render: function (v) {
                  var running = v.version === vs.current;
                  var b = running ? null : UI.btn(t('v.rollback'), 'undo', function () { UI.busy(b, rollback(v, load)).catch(UI.fail); }, 'ghost sm');
                  return h('span.btn-row', { style: { justifyContent: 'flex-end' } }, UI.btn(t('v.view'), 'log', function () { view(v, running, load); }, 'ghost sm'), b);
                } }
              ], list));
            }).catch(UI.fail);
          }
          load();
        });
      }
      return { routes: { 'versions': page } };
    }
  });
})();
