# 041：Admin API 的加密隧道，在 API 令牌页面管理

[English](041-admin-api-tunnel.md) | [简体中文](041-admin-api-tunnel.zh-CN.md)

状态：已接受（2026-12-10）。建立在[决定 005](005-admin-api.zh-CN.md)（Admin API 及其令牌）与
[决定 040](040-api-tokens.zh-CN.md)（工作台签发的 API 令牌）之上。对应[开发计划](../dev-plan.zh-CN.md)中的迭代 I254。

## 背景

Admin API 默认监听回环地址，非回环地址需要 `token_file` 与 TLS（005）。想从其他主机访问它的人只有两种选择：给
API 自己一个带 TLS 的公网地址，或在它前面自建一个代理。用户于 2026-12-10 提出：在 API 令牌页面单独配置一个加密隧道——
API 留在 `127.0.0.1`，隧道监听 `:port`，其流量中转给 API；两个监听都应出现在“监听”和“概览”页面。

## 决定

1. **专用隧道，而不是配置里的代理。** `admin.tunnel` 是由 Admin API 自己的服务启动并持有的 TLS 监听，把每个请求转发到
   `admin.address`。隧道启用时，API 自己的地址必须是回环地址或 Unix 套接字，使两者之间的链路不经过网络。隧道不是引擎监听或
   路由：它属于 Admin API，因此不会被改成一个没有保护的代理，并与 API 一起报告。
2. **在隧道处校验令牌。** 隧道接受 `admin.token_file` 的令牌或 store 中的令牌，与 API 相同，并像 API 自己的检查那样把连接
   标记为已认证；API 会再校验一次。完全没有令牌时隧道答 `503` 并提示签发一个，因此启用隧道绝不会暴露开放的本地 API；在页面上
   没有令牌时启用会被拒绝（`409`）。
3. **`admin.tunnel` 是默认值，store 是实时设置。** 该块包含 `enabled`、`address`、`cert`、`cert_file`、`key_file`、
   `client_ca_file` 与 `max_conns`。工作台的 **API 令牌** 页面（Admin API 卡片）把同样的字段写入 store 的
   `admin_tunnel` 分区，该分区优先于块，并立即生效：绑定新监听、关闭旧监听；无法服务的修改保持原隧道不变。“恢复为
   admin.tunnel”删除该分区并重新应用块。没有 `admin.store` 时设置只在内存中，页面会说明。
4. **三种证书来源，默认使用 Admin API 的。** `cert: "admin"`（默认）使用 `admin.cert_file` 与 `key_file`；`"own"`
   使用隧道自己的 `cert_file` 与 `key_file`；`"self"` 生成一次自签名证书，保存在 store 的 `admin_tunnel_cert` 分区，
   并显示其 SHA-256 指纹供客户端固定。任何来源都可以通过隧道的 `client_ca_file` 要求客户端证书，作为令牌之外的第二因素。
   基于文件的来源在文件变化时重新读取，与 API 相同。
5. **转发器，流式且有界。** 隧道是 net/http 服务，不使用 fib 的 worker，采用与 API 相同的超时与头部上限，`max_conns`
   个连接（四分之一留给已认证的客户端，与 API 相同），连接被接受后 5s 内没有发出已认证请求即关闭。它用 HTTP/1.1 反向代理
   转发到 API 实际绑定的地址，请求与响应体、服务器发送事件均随到随转。API 自己使用 TLS 时，回环链路使用 HTTPS 且不校验
   API 的证书：外部 TLS 才是客户端校验的，而链路在本机。
6. **两个监听都被报告。** `GET /admin-api` 与 `GET /status` 带上 `admin`：API 的配置地址与实际绑定地址、是否 TLS、
   是否要求令牌以及是否强制执行；隧道的设置、来源、绑定地址、运行状态、指纹与错误。**监听** 页面与 **概览** 的监听块经
   `gateway/listeners.js` 都列出它们，并链接到修改它们的页面。`PUT /admin-api/tunnel` 设置并应用隧道，
   `DELETE /admin-api/tunnel` 恢复默认，两者都在 API 令牌或控制台登录及其集群管理员检查之后。
7. **助手只读它们，从不修改。** `admin_api` 与 `admin_tokens` 报告监听、隧道与令牌（从不含密钥，也不含 API 自己的地址，
   工具像 `admin.address` 一样隐藏它），`admin-api-access` 技能负责解释、诊断并告诉用户该设置什么。隧道属于 `admin`，
   助手从不提议修改 `admin`：安全设置由人在页面上开启。

## 后果

- 从其他主机访问 API 现在只需：签发令牌、启用隧道，然后把令牌作为 `Authorization: Bearer` 发到 `https://host:port`。
  API 自己的地址留在回环地址，且不会展示给助手。
- 修改隧道无需重启；API 自己的地址仍需要重启，因为它来自引导配置。没有 store 时自签名证书每次重启都会变化，页面会说明；
  有 store 时它会保留，即使页面恢复为默认。
- 隧道返回 `503` 表示完全没有令牌；`401` 表示请求的令牌缺失、错误、过期或已吊销；`502` 表示 API 自己没在监听。隧道的
  “最近使用”就是 API 的，令牌页面会显示。
- 隧道与 API 一样有界并被审计：其修改在控制台用户下记入审计日志；API 自己的日志与指标区分不出隧道客户端与直连客户端。
