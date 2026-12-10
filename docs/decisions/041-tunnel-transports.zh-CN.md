# 041：隧道的传输：KCP、HTTP/2，以及一个角色可配多种协议

[English](041-tunnel-transports.md) | [简体中文](041-tunnel-transports.zh-CN.md)

状态：已接受（2026-12-10）。建立在[决定 028](028-llm-and-tunnel.zh-CN.md)（隧道与 LLM 作为 fit 配置的角色）
与[决定 035](035-link-tokens.zh-CN.md)（链路的令牌）之上。迭代为[开发计划](../dev-plan.zh-CN.md#i253-隧道的-kcp-与-http2-传输--done)
中的 I253。

## 背景

隧道的链路此前走五种协议：tcp 与 tls（明文 TCP，或 TLS 1.3 上的 TCP）、ws 与 wss（明文或 TLS 上的
WebSocket）、quic（UDP 上 QUIC 连接中的一条流）。它们覆盖了常见网络，却没有覆盖两类 fit 经 fib 已经能到达
的网络：一类严重丢包、延迟或限制 TCP，适合用 KCP；另一类只放行 HTTP/2，或 hub 前面有终止 TLS、以 HTTP/2
连接 hub 的代理。fib 两者都有：`fib/kcp` 是与 kcp-go、kcptun 协议兼容的 KCP，`fib/http` 提供全双工请求流的
HTTP/2，隧道正在其列。用户于 2026-12-10 要求把 fib 支持的、能做隧道载体的协议都做成隧道协议，点名了
QUIC、KCP、WebSocket 与 HTTP/2，并要求每个角色都能配置多种协议。

## 决定

1. **KCP 链路，`kcp://`。** 引擎 UDP 绑定上的一个 KCP 会话，采用 kcptun 的 “fast3”：流模式、无延迟、10ms
   间隔、快速重传、不开拥塞控制。KCP 没有握手也没有关闭，所以拨号立即就绪，hub 收到第一帧时才知道这个会话；
   链路的 `CloseAfterSend` 会等待已排队的数据被确认，最多 10 秒，然后关闭。监听器的会话数以 hub 的
   `max_links` 为上限，链路的发送队列与其他传输一样有上限。
2. **HTTP/2 链路，TLS 上的 `h2://`，明文的 `h2c://`。** 一条链路是监听路径（默认 `/tunnel`）上的一个 HTTP/2
   请求：请求体承载节点或 proxy 发出的内容，响应体承载 hub 发出的内容，流是全双工的，两个方向的字节就是链路
   的帧。服务器以 200 接受并保持流打开；客户端收到这个应答后才打开自己的一侧。`h2` 是 ALPN 为 `h2` 的
   TLS 1.3；`h2c` 是带先验知识的明文 HTTP/2，用于在 hub 前面终止 TLS 的代理。
3. **用 HTTP/2 的双工，而不是 extended CONNECT。** fib 的 HTTP 服务器有 extended CONNECT 隧道（RFC 8441），
   处理器用 `Context.Upgrade` 切换过去，fit 在服务端可以用；但 fib 的 HTTP 客户端没有 HTTP/2 的隧道入口，
   `StartUpgrade` 只支持 HTTP/1.1。fib 的双工两端都有（`Context.ServeDuplex`，以及请求体与响应体同时流式
   传输），所以这个传输是一个由服务器按双工处理的 POST。将来 fib 若提供客户端 extended CONNECT，链路的帧不变；
   只在 fit 自己的两端之间的 HTTP 分组会变，两端一起升级即可。
4. **一个角色列出多种协议。** hub 列出监听，各自有协议与地址；节点或 proxy 列出端点，按顺序尝试，失败时用下一
   个。没有把角色绑定到一种协议，连接池的链路在一次回退之后可以走不同端点。不新增同时拨一个 hub 的多个端点：
   顺序是回退顺序。
5. **链路靠什么保护仍由协议决定。** tcp、ws、h2c 与 kcp 明文承载帧，非回环地址上需要 hub 的 `body_password`；
   tls、wss、h2 与 quic 按 `pin` 或 `ca_file` 校验 hub 的证书，h2 的 ALPN 只提供 `h2`。KCP 自身的加密不用：
   `body_password` 已经认证并加密每一帧，两层会付两倍代价，还让同一个秘密存在于两处。
6. **与其他部分一样有界。** h2 或 h2c 监听把请求头上限定为 16 KiB、到达时间限定为 10 秒，只提供 HTTP/2，并在
   连接 5 分钟没有流时退役；链路的读取用 32 KiB 缓冲，发送用有界队列，超出即关闭链路；KCP 监听器的会话数即
   其 `MaxSessions`。fib 的 worker 上不做任何可能等待的事：传输在自己的 goroutine 上写，h2 客户端的请求体由
   客户端的上传 goroutine 读取。
7. **助手内容随功能同批交付。** 提示词写出这些协议，`tunnel-setup` 技能说明选哪种、为什么，隧道失败的监听与
   出错的上联加上 **问 AI** 按钮，文档、参考与 schema 的中文在同一迭代内跟上。

## 被否决的方案

- **先给 fib 的 HTTP/2 客户端加 extended CONNECT 隧道。** 那是常规的 HTTP/2 隧道，但它在 fib 里是更大的改动，
  要自带流控与测试，而 fib 的双工已经给出同一条流。传输以后可以迁移过去。
- **用 KCP 自己的加密（`fib/kcp` 的 Crypt）。** 链路的帧已经在 `body_password` 下认证并加密；再加一层密码
  会付两倍 CPU，并让同一个秘密存在于两处。
- **用一个端口自动识别协议**（fib 的 `multiproto`，网关监听便如此）。隧道的每种协议目前各占一个端口，页面和
  防火墙规则一看就懂；识别端口的监听会隐藏监听提供的是哪种协议，而客户端并不需要。
- **现在加 h3（HTTP/3）。** 它就是 QUIC，`quic://` 已经在承载；HTTP/3 的分组只会多一条客户端路径，而流已经
  提供了它给出的东西。

## 后果

- `config.TunnelKCP`、`TunnelH2` 与 `TunnelH2C` 是监听与端点的协议；`h2` 需要证书并带路径，`h2c` 与 `kcp`
  在非回环地址上需要 `body_password`。
- 隧道的传输包为 `tunnel/internal/transport/kcp` 与 `tunnel/internal/transport/h2`；hub 与 uplink 都引入两者。
- 更早版本的 fit 不能拨 `h2://`、`h2c://` 或 `kcp://` 端点；hub 可以在旧协议之外同时提供新协议，让节点与
  proxy 逐个升级。
- 链路的帧协议不变：同样的注册、调用、通知与隧道帧跑在每一种传输之上。
