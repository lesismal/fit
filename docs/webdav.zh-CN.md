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

## 媒体库

`library` 代替 `root`，以只读方式提供一个 `media_library`，供 Infuse、Kodi、VLC 等经 WebDAV 浏览和播放：

```json
{"match": {"path": ["/media", "/media/*"]},
 "middleware": [{"module": "basic_auth", "params": {"users": [{"username": "tv", "password_hash": "$2a$14$..."}]}}],
 "handler": {"module": "webdav", "params": {"library": "films"}}}
```

- **内容**：可服务条目的文件（各清晰度、音频、字幕与海报），位于各自根目录下的路径，多个根目录合并为一棵树（两个根目录有同一路径时取第一个根目录的）。
  sidecar、媒体库不列出的文件和探测失败的条目都不在其中。
- **列表来自目录（catalog）**而非磁盘：PROPFIND 或目录列表不触碰磁盘，树随每次扫描结束而变化。文件在媒体库的文件池上读取，打开方式与 vod 处理器相同：
  扫描后已改变的文件在下次扫描前应答 404，路径现在通向根目录之外的应答 403。文件池在 `file_timeout` 内无法接手读取时（队列已满，或工作者都被卡住的磁盘占着），
  请求应答 503 并带 `Retry-After`，媒体库首次扫描结束之前也是如此。
- **只读**：OPTIONS、GET、HEAD 与 PROPFIND，并报告 `DAV: 1`，客户端因此以只读方式挂载。只有 `prefix`、`read_only`、`dotfiles`、`browse`
  以及 PROPFIND 与 XML 的上限适用；与之同时设置 `root`、`user_dirs`、用户列表、`shared_locks`、锁与上传的上限或 `disk_io_timeout` 会被拒绝。
- 提供媒体库的路由不修改任何东西，没有认证也不会在加载时警告；谁能读这个媒体库由路由决定，与任何共享一样。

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

上传受 `limits.max_streamed_body_bytes`（默认 1 GiB，作用于所有监听）约束：传更大的文件需调大它，并用 `max_upload_bytes` 单独约束本处理器。
对整棵树的 PROPFIND（Depth infinity）除非设置 `allow_propfind_infinity` 否则拒绝，且最多应答 `max_propfind_responses` 个资源。

## 锁

锁保存在内存中，按所服务的目录归属：服务同一目录的各路由共享锁，只要仍有配置服务该目录，锁就跨配置重载保留。最多持有 `max_locks` 个，
每个不刷新最长 `max_lock_timeout`（1h）。工作台的 WebDAV 页面会列出它们，并能移除崩溃的客户端留下的锁。

每个实例默认各自保存锁。多个 fit 实例在负载均衡之后服务同一目录（如 NFS 上）时，用 `shared_locks` 把锁保存在 Redis 中，
使客户端经一个实例锁住的文件无法经另一个实例修改：

```json
{"module": "webdav", "params": {"root": "/mnt/nfs/dav", "shared_locks": {
  "name": "team-dav", "redis": {"address": "10.0.0.5:6379", "password_file": "/etc/fit/redis.pw"}
}}}
```

- **Redis 6.2 或更新版本，或 Valkey**，单机或主节点，不支持 Redis Cluster。每次锁操作（LOCK、UNLOCK、刷新，或修改所做的检查）
  是一次 Lua 脚本执行，因此跨实例原子；锁按 Redis 的时钟过期，与各实例的时钟无关。其 `maxmemory-policy` 须为 `noeviction`；
  `max_locks` 约束所有实例的锁之和。
- **`name`** 指明这些锁属于哪个目录：服务该目录的每个实例设置相同的值。不设置时为 root 的绝对路径，所有实例把目录挂载在同一路径时即可。
  键以 `prefix`（`fit/webdav/`）开头，后接 name。
- **Redis 无法访问时**（在 `request_timeout`（2s）内），修改、LOCK、UNLOCK 与刷新应答 503 并带 `Retry-After`，绝不当作没有锁来服务；
  GET 与 PROPFIND 照常（此时 PROPFIND 不显示锁）。失败后实例等一秒再访问 Redis，期间立即应答 503，而不是让每个请求都等到超时。
- **一个实例上已在进行的修改**，在另一实例授予锁时会完成，如同它恰在加锁前结束；检查与修改在每个实例内是一步，跨实例则不是。

不用 `shared_locks` 时，请用会话粘滞把一个客户端的写入固定到一个实例。无论哪种方式，fit 集群的管理端都不参与：锁属于数据面，
在各实例与 Redis 之间。

## 运维

Admin API（受其令牌保护）：

| 方法与路径 | 作用 |
| --- | --- |
| `GET /webdav` | 所服务的目录：路由数、锁及其上限（`locks_in` 为 `memory` 或 `redis`，后者计数为所有实例的）、按方法的请求数、上传与下载字节、成功替换目标与失败的上传，以及因磁盘繁忙拒绝的请求 |
| `GET /webdav/locks[?root=]` | 当前持有的锁：路径、令牌、深度、范围、用户、所有者与到期时间 |
| `DELETE /webdav/locks/{token}` | 移除一个锁，无论谁持有 |
| `POST /hash-password` | 密码的 bcrypt 哈希，供工作台的共享向导使用 |

指标（按 `root`）：`fit_webdav_requests_total`（按 `method`）、`fit_webdav_bytes_total`（按 `direction`：`upload` 与 `download`）、
`fit_webdav_puts_total`（按 `result`：`ok` 与 `failed`）、`fit_webdav_locks`（使用 `shared_locks` 时为所有实例的，取最近一次锁操作所见）、`fit_webdav_overloaded_total`；以及按池的
`disk_io_timeout` 的 `fit_webdav_pool_queued`。每个请求也会记入访问日志，方法按客户端发送的原样（PROPFIND、MOVE 等）。

## 助手

[助手](console.zh-CN.md#webdav)用两个只读工具读取运行中的共享及其锁，并用一个提案工具移除崩溃客户端留下的锁：

| 工具 | 级别 | 作用 |
| --- | --- | --- |
| `webdav_shares` | `read` | 当前提供的目录：各根目录、锁的存放方式（`memory`，或配置 `shared_locks` 时的 `redis`）、已持有的锁与 `max_locks`、服务它的路由、按方法的请求数、上传与下载字节数、替换了目标文件的上传与失败的上传，以及磁盘繁忙时的 503 |
| `webdav_locks` | `read` | 已持有的锁：根目录、路径、id、深度、类型、持有该锁的用户、持有者，以及未续期时的到期时间 |
| `webdav_unlock_propose` | `propose` | 在人应用提案时经 `DELETE /webdav/locks/{token}` 按 id 移除锁 |

共享的设置、用户与只读名单属于配置：助手用 `config_get` 读取 `routes`。锁的令牌以锁的 `id` 到达模型；口令哈希不会。
技能 `webdav-setup` 根据描述配置共享（目录或媒体库、用户、只读名单、`user_dirs`、`shared_locks`），并找出客户端
被拒的原因（`401`、`403`、`405`、`413`、`423`、磁盘池的 `503`、被拒绝的整树 `PROPFIND`）；WebDAV 页面的共享与锁
带有运行它的**问 AI** 按钮。

## 测试

处理器的测试覆盖前缀下的每个方法、用户、用户目录、只读用户、各项限额，以及卡住的磁盘（在超时内应答 503）。借助 Docker 中的 Redis：
共享锁经两个实例轮流操作，应答与 fib 的内存锁一致；服务同一目录的两个处理器相互保护被锁的文件；Redis 停止应答时在超时内应答 503，
恢复后锁仍在。经运行中的 fit
（`test/e2e/webdav_test.go`）：HTTP/1.1 与 h2c 上按长度和 chunked 上传 12 MiB；超过上限的上传应答 413，目标保持原样；慢上传与慢下载期间
其他请求照常服务；上传、下载和 3000 个条目的 PROPFIND 中途断开，不留临时文件。媒体库视图（`library_test.go`）：两个根目录合并后的目录树、带 Range 的读取与 PROPFIND 给出的 ETag、所有修改 405、
已改变的文件在下次扫描前 404、已删除的随扫描消失、文件池被占满时在 `file_timeout` 内应答 503。CI 的 `webdav-clients` 任务对 fit 二进制运行 litmus
（全部测试集）、rclone 与 cadaver（`FIT_WEBDAV_CLIENTS=1 go test -run TestWebDAVClients ./test/e2e`，三者需在 PATH 中）。
