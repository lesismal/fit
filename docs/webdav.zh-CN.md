# WebDAV

[English](webdav.md) | [简体中文](webdav.zh-CN.md)

fit 的 `webdav` 处理器用 fib 的 `webdav` 包以 WebDAV（RFC 4918，第 1、2 类）提供目录：可作为 macOS Finder、Windows
资源管理器和 Linux 文件管理器的网络驱动器，可作为 rclone、Cyberduck、Joplin、Obsidian、Zotero 的同步目标，也可供 Infuse、
Kodi、VLC 浏览。它在 HTTP/1.1、HTTP/2 和 HTTP/3 上应答全部 WebDAV 方法，经 fit 通过 WebDAV 一致性测试 litmus：104 项全部通过，
包括在 `basic_auth` 之后、在前缀之下以及在用户自己的目录中。

处理器自身不认证任何人：由路由上的中间件认证（`basic_auth`、`forward_auth`、`jwt` 或 `client_cert`），处理器服务中间件放行的用户。
全部参数见[配置参考](reference/config.md)中的 `webdav`。

## 一个共享

```json
{
  "match": {"path": ["/dav", "/dav/*"]},
  "middleware": [{"module": "basic_auth", "params": {
    "users": [{"username": "alice", "password_hash": "$2a$14$..."},
              {"username": "guest", "password_hash": "$2a$14$..."}]
  }}],
  "handler": {"module": "webdav", "params": {"root": "/srv/dav", "read_only_users": ["guest"]}}
}
```

哈希由 `fit hash-password` 生成。共享所在的 URL 路径取自路由，此处为 `/dav`；路由以其他方式匹配时用 `prefix`。工作台的
**WebDAV** 页面几步即可写出这样的路由（目录、路径、用户及其密码、谁只读），显示各客户端的挂载地址，并像其他修改一样经审核后保存。

可写的共享所在路由没有做认证的中间件，这是合法的（适用于可信网络），但加载配置时会给出警告（`fit validate`、`fit run`、Admin API）。

## 谁能做什么

- **锁归用户**：锁以中间件放行的用户的名义取得，其他用户即使拿到令牌，也既不能解锁，也不能在锁下写入。
- **`read_only`** 只服务 OPTIONS、GET、HEAD 和 PROPFIND，其他方法一律 405，并报告 WebDAV 第 1 类，Finder 与资源管理器因此以只读方式挂载。
  **`read_only_users`** 中的用户如此服务；设置 **`write_users`** 后只有其中的用户能写，其他人（包括没有中间件认证的请求）只读。
- **`user_dirs`** 把 `root/<用户名>` 作为每个用户的整个共享，在其首次请求时建立：碰不到任何别人的东西，锁也一样。没有用户的请求应答 403；
  用户名不能在所有平台上作目录名的（为空、以点开头、含 `/`、`\`、控制字符或 `<>:"|?*` 之一）、或与此前服务过的用户只差大小写的
  （在 macOS 和 Windows 上两者会共享文件）也应答 403。一份配置生效期间最多为 10000 个用户提供目录。
- **`dotfiles`** 默认 `allow`，因为 Finder 会在复制的文件旁写 `._` 与 `.DS_Store` 文件；`deny` 隐藏以点开头的名字（404，且不出现在列表中）。
  以 `.davprops`（死属性）和 `.fib-webdav-`（临时文件）开头的名字是处理器自己的，无论如何都应答 403。
- **`browse: false`** 对浏览器 GET 目录应答 403；WebDAV 客户端用 PROPFIND 列目录，不受影响。

## 客户端

| 客户端 | 地址 | 说明 |
| --- | --- | --- |
| macOS Finder | 前往 → 连接服务器，`https://host/dav/` | 会写 `._` 与 `.DS_Store` 文件：保持 `dotfiles: allow` |
| Windows 资源管理器 | 映射网络驱动器，`\\host@SSL\dav` | 只在 HTTPS 下接受 Basic 认证；超过 50 MB 的文件需要调大客户端注册表的 `FileSizeLimitInBytes` |
| GNOME 文件、KDE Dolphin | `davs://host/dav/` | |
| davfs2 | `mount -t davfs https://host/dav/ /mnt/dav` | 每打开一个文件取一个锁：`max_locks`（10000）要足够 |
| rclone | `rclone config create dav webdav url=https://host/dav/ vendor=other` | 依赖处理器给出的 ETag 与修改时间 |
| cadaver、Cyberduck、同步类应用 | `https://host/dav/` | |

工作台的 WebDAV 页面会根据路由及其监听推算这些地址。

## 磁盘与限额

fib 的 worker 从不等待磁盘：请求的每个文件系统调用都在大小与队列都有界的 goroutine 池上执行。池在 `disk_io_timeout`（30s）内无法接手的请求
（队列已满，或工作者都被卡住的磁盘占着）应答 503 并带 `Retry-After`。上传边到达边写入目标旁的临时文件，正文完整后才替换目标，
因此失败或中断的上传保留旧内容；比磁盘快的客户端会被放缓。PROPFIND 与 GET 按客户端接收的速度写出。目录经 `os.Root` 访问：
任何请求都出不了目录，无论经 `..` 还是符号链接。

上传受 `limits.max_body_bytes`（默认 16 MiB，作用于所有监听）约束：传更大的文件需调大它，并用 `max_upload_bytes` 单独约束本处理器。
对整棵树的 PROPFIND（Depth infinity）除非设置 `allow_propfind_infinity` 否则拒绝，且最多应答 `max_propfind_responses` 个资源。

## 锁

锁保存在内存中，按所服务的目录归属：服务同一目录的各路由共享锁，只要仍有配置服务该目录，锁就跨配置重载保留。最多持有 `max_locks` 个，
每个不刷新最长 `max_lock_timeout`（1h）。工作台的 WebDAV 页面会列出它们，并能移除崩溃的客户端留下的锁。

在集群中，每个成员各自保存锁：多个成员服务同一目录（如 NFS 上）时，请用会话粘滞把一个客户端的写入固定到一个成员。跨成员共享锁已在计划中（I241）。

## 运维

Admin API（受其令牌保护）：

| 方法与路径 | 作用 |
| --- | --- |
| `GET /webdav` | 所服务的目录：路由数、锁及其上限、按方法的请求数、上传与下载字节、成功替换目标与失败的上传，以及因磁盘繁忙拒绝的请求 |
| `GET /webdav/locks[?root=]` | 当前持有的锁：路径、令牌、深度、范围、用户、所有者与到期时间 |
| `DELETE /webdav/locks/{token}` | 移除一个锁，无论谁持有 |
| `POST /hash-password` | 密码的 bcrypt 哈希，供工作台的共享向导使用 |

指标（按 `root`）：`fit_webdav_requests_total`（按 `method`）、`fit_webdav_bytes_total`（按 `direction`：`upload` 与 `download`）、
`fit_webdav_puts_total`（按 `result`：`ok` 与 `failed`）、`fit_webdav_locks`、`fit_webdav_overloaded_total`；以及按池的
`disk_io_timeout` 的 `fit_webdav_pool_queued`。每个请求也会记入访问日志，方法按客户端发送的原样（PROPFIND、MOVE 等）。

## 测试

处理器的测试覆盖前缀下的每个方法、用户、用户目录、只读用户、各项限额，以及卡住的磁盘（在超时内应答 503）。经运行中的 fit
（`test/e2e/webdav_test.go`）：HTTP/1.1 与 h2c 上按长度和 chunked 上传 12 MiB；超过上限的上传应答 413，目标保持原样；慢上传与慢下载期间
其他请求照常服务；上传、下载和 3000 个条目的 PROPFIND 中途断开，不留临时文件。CI 的 `webdav-clients` 任务对 fit 二进制运行 litmus
（全部测试集）、rclone 与 cadaver（`FIT_WEBDAV_CLIENTS=1 go test -run TestWebDAVClients ./test/e2e`，三者需在 PATH 中）。
