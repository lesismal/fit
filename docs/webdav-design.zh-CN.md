# fit WebDAV 设计

> 状态：**2026-12-02 已审核通过**（§11 五点均按本文倾向）。fib A105、A106、A107 已完成（见
> [fib-api-requests.md](fib-api-requests.md#a105-webdavs-filesystem-work-off-fibs-workers)），I237、I238 已完成；
> 各项已拆进 [dev-plan](dev-plan.md#webdav)，I237、I238 与本文不同之处见其“待审的决定”。I239、I240 待做，
> I240 时补英文版、`docs/webdav.md` 和配置参考，本文件随之并入 dev-plan。

## 1. 目标与场景

fib 已有完整的 [`webdav`](https://github.com/lesismal/fib/tree/main/webdav) 包（RFC 4918 class 1+2，litmus 104 项全过，rclone /
cadaver / macOS `mount_webdav` 实测）。fit 要做的是把它变成一个**可配置、带认证、遵守 fit 规则、能在
工作台管理**的功能：

| 场景 | 客户端 | 需要的能力 |
| --- | --- | --- |
| 把服务器上的目录挂成网盘 | macOS Finder、Windows 资源管理器、Linux davfs2、iOS/Android 文件 App | 读写、锁、Basic 认证（HTTPS） |
| 同步 / 备份 | rclone、Cyberduck、Joplin、Obsidian 插件、Zotero | 大文件流式上传、断连不留残文件、ETag |
| 家庭影音 | Infuse、Kodi、VLC、nPlayer | 只读、Range、目录浏览快 |
| 多用户各自一块空间 | 以上全部 | 每用户主目录、只读/读写分权 |

**不做**：CalDAV/CardDAV、WebDAV ACL（RFC 3744）、DeltaV 版本控制、SEARCH（RFC 5323）、Digest 认证。

## 2. 总体形态

一个新的 handler 模块 **`webdav`**（`handler/webdav`，ID `handlers.webdav`），像 `static` 一样挂在
任意 route 上；认证复用现有中间件（`basic_auth`、`client_cert`、`forward_auth`、access lists），
handler 自己不做认证，只从 `observe.Entry.User` 读出“谁在请求”。

```fit
site dav.example.com {
	middleware basic_auth {
		users { alice $2a$... ; bob $2a$... }
	}
	route /dav/* {
		handler webdav {
			root       /srv/dav
			prefix     /dav
			user_dirs  true          # alice 看到 /srv/dav/alice，bob 看到 /srv/dav/bob
			read_only_users [guest]
		}
	}
}
```

```
client ──HTTPS──▶ fib worker ──▶ basic_auth ──▶ handler.webdav
                                                   │ 解析 user → FileSystem(root 或 root/user)
                                                   │ fib webdav.Handler（锁、If、PROPFIND…）
                                                   ▼
                                        fit 磁盘池（有界、超时 503）◀── 所有文件系统调用
```

## 3. 关键问题：fib/webdav 目前在 worker 上做磁盘 I/O（需要 fib A105）

fit 规则 1/4：fib worker 上不能有同步磁盘 I/O，阻塞工作必须进有界池并有超时。fib `webdav.Handler`
现在直接在 worker 上调 `FileSystem`（Stat/Open/Readdir/Rename…），PUT 的 `OnBody` 里同步写文件，
PROPFIND 流式输出时“backlog 超 64 KiB 就等待”也是阻塞等待。这些在 fit 里都不允许，按规则 15 应在 fib
里补，不在 fit 里绕。

**A105（fib）：webdav 的执行器钩子与非阻塞路径**

1. `Handler.Offload func(work func(error))`（实际实现的形态）：设置后，每个请求的文件系统工作都交给它执行，
   Handler 负责 retain；池满或排队超时时 fit 的池以错误调用 `work(err)`，Handler 答 503 并带 `Retry-After`。
   不设置时行为与今天相同（内联），对 fib 现有用户零影响。
2. **PUT 流式写**：`OnBody` 拷贝数据后交给执行器写入临时文件；待写字节超过水位时 `HoldReads`，
   写完后放开（规则 8 联动背压）。仍保持现有“临时文件 + rename，失败/断连删除临时文件”的原子语义。
3. **PROPFIND 不阻塞等待慢客户端**：backlog 超水位时让出执行器槽位，用 fib 的可写通知（A2）
   在可写时再续上遍历，避免一个慢读者长期占住池里的一个 goroutine。
4. **GET/HEAD**：`Dir` 的文件走 fib 的异步发文件（A3），而不是在 worker 上 `ServeContent`。
5. **`MemLS` 上限**：`MaxLocks`（默认如 10000），超出答 503，满足规则 11。

fit 用 A105 的方式：`Offload` 接到 fit 现有的文件池（`handler/static` 用的同一种有界池，可配置
`disk_io_timeout`），因此 fit 侧不需要包一层自己的线程模型。

## 4. 配置（handler `webdav` 的参数）

编译期完成所有解析（规则 12）：root 打开为 `os.Root`、用户目录映射、权限集合都在加载配置时建好。

| 字段 | 默认 | 说明 |
| --- | --- | --- |
| `root` | 必填 | 服务的目录；不能经由 `..`/软链出界（fib `Dir` 基于 `os.Root`） |
| `prefix` | route 的路径前缀 | 从 URL 去掉的前缀，回写到所有 href |
| `read_only` | false | 只允许 OPTIONS/GET/HEAD/PROPFIND，其他方法 405（`Allow` 相应变化，`DAV` 头仍报 1,2 但 LOCK 拒绝） |
| `user_dirs` | false | 每个认证用户的根是 `root/<user>`，首次访问时创建；匿名请求 403 |
| `read_only_users` / `write_users` | 空 | 按用户名分权；`write_users` 非空时只有其中的人能写 |
| `dotfiles` | `allow` | `deny` 时以点开头的名字 404 且不出现在 PROPFIND；默认 `allow`，因 Finder 要写 `._*` 与 `.DS_Store`（§8） |
| `max_upload_bytes` | 0（不限，受全局限制） | 单个 PUT 上限，超出 413；配合 `Config.StreamRequestBody` 流式 |
| `max_lock_timeout` | `1h` | 直通 fib |
| `max_locks` | 10000 | 直通 A105 |
| `allow_propfind_infinity` | false | 直通 fib |
| `max_propfind_responses` | 100000 | 直通 fib |
| `max_xml_bytes` | 1 MiB | 直通 fib |
| `disk_io_timeout` | `30s` | 一次文件系统操作在池里排队+执行的上限，超出 503 |
| `browse` | true | 浏览器 GET 目录时给 HTML 列表（fib 已有）；false 时 405 |

锁的主体（`Principal`）固定取 `observe.Entry.User`：配了认证中间件，锁就绑定到用户；没配就是匿名共享。
**配置检查**：`webdav` route 前没有任何认证中间件且未设 `read_only` 时，`fit check` 给警告（不报错，
内网匿名可写是合法用法）。

## 5. 认证与客户端兼容

- **Basic over HTTPS** 是所有主流客户端都支持的最大公约数。Windows Mini-Redirector 默认拒绝明文 HTTP
  上的 Basic，文档写明要 HTTPS（fit 自动证书即可）。
- bcrypt 校验已在 `basic_auth` 的独立池里、结果缓存（WebDAV 客户端每个请求都带 Authorization，缓存很关键，
  已有）。
- `client_cert`、`forward_auth`、access lists（白/黑名单）都可直接组合，无需改动。
- 不做 Digest：fit 的密码存的是 bcrypt，无法做 Digest；Digest 也已过时。

## 6. 工作台与 Admin API

- **route 编辑器**：`webdav` 的参数来自 schema，表单自动生成；加一个“共享目录”快捷向导：选目录 →
  选用户/只读 → 生成 `basic_auth + webdav` route，并显示各平台的挂载地址（`https://host/dav/`、
  `davs://…`、Windows `\\host@SSL\dav`）。
- **Admin API**：
  - `GET /webdav/{route}/locks`：当前锁（根、深度、主体、剩余时间）；
  - `DELETE /webdav/{route}/locks/{token}`：强制解锁（客户端崩溃留下的锁）。
- **指标**：按方法计数、上传/下载字节、PUT 失败（含断连丢弃）、当前锁数、池排队与 503 次数。
- 访问日志：沿用 observe，method 字段自然包含 PROPFIND/MOVE 等。

## 7. 集群

第一阶段：锁在每个进程内存（`MemLS`）。集群多个成员服务**同一共享目录**（NFS 等）时，各自的锁互不
可见——文档写明“WebDAV 写入请固定到一个成员（会话粘滞）”。第二阶段（I241）再做跨成员共享的
`LockSystem`（走集群成员链路），以及 fib `Handler` 的命名空间持有只在单 Handler 内有效这一限制的说明。

## 8. 已知客户端坑（实现时处理并写入文档）

- **macOS Finder**：写 `._name` AppleDouble 与 `.DS_Store`，`dotfiles: deny` 会让 Finder 复制报错。
  我的倾向：webdav 的 `dotfiles` 默认 `allow`（与 static 不同，§4 表里的默认值随之改），
  只有 `.davprops`、`.fib-webdav-` 这类 fib 保留名永远 403（见 §11 第 2 点）。
- **Windows**：上传后发 PROPPATCH `Win32LastModifiedTime`（fib 已支持）；单文件默认 50 MB 下载上限是
  客户端注册表问题，写进文档。
- **Linux davfs2**：会大量 LOCK；`max_locks` 要足够。
- **rclone**：依赖 `getetag`/`getlastmodified`，fib 已有。

## 9. 测试（规则 13、20、26）

- handler 单测：配置编译、用户目录映射、读写分权、`read_only` 的方法表、dotfiles、前缀。
- 规则 13 的数据面测试：慢客户端下载、慢上传（触发 HoldReads 背压）、超大 PUT（流式不进内存）、
  上传中途断连（无残留临时文件、旧内容完好）、PROPFIND 慢读者不占满池、池满答 503。
- 经过 fit 的互操作：复用 fib 的 litmus / rclone / cadaver 脚本，对 `basic_auth + webdav` 的 fit 实例跑一遍，
  放进现有 interop CI job（Linux 容器）。
- 只跑 CI 级测试，不跑压测。**需要基准任务测量的**：大目录 PROPFIND Depth 1、Finder 挂载浏览延迟、
  PUT/GET 大文件吞吐（对比 nginx-dav / Apache mod_dav / rclone serve webdav），在 dev-plan 里标记“未测、未优化”。

## 10. 拆分与顺序

| 编号 | 内容 | 依赖 |
| --- | --- | --- |
| fib **A105** | `Offload` 钩子、PUT 异步写+背压、PROPFIND 非阻塞续写、GET 异步发文件、`MaxLocks` | — |
| **I237** | `handler/webdav`：配置、编译、接 fit 文件池、`read_only`、前缀、dotfiles、限额 | A105 |
| **I238** | 认证联动：Principal、`user_dirs`、`read_only_users`/`write_users`、`fit check` 警告 | I237 |
| **I239** | Admin API（锁列表/强制解锁）、指标、工作台向导与挂载地址 | I237 |
| **I240** | 规则 13 数据面测试、经 fit 的 litmus/rclone/cadaver CI、文档（中英）、配置参考 | I237–I239 |
| I241（第二阶段） | 集群共享锁 | I240 |
| I242（第二阶段） | 媒体库只读视图：`library: <name>` 直接把 medialib 的库暴露为 WebDAV（给 Infuse/Kodi） | I240 |

A105 先在 fib 做完并推到 fib `main`，fit 按 commit hash 升级（规则 19）；I238/I239 可在 I237 之后并行。

## 11. 已定的点（2026-12-02 审核通过）

1. **范围**：第一阶段 A105 + I237–I240，集群锁（I241）和媒体库视图（I242）放第二阶段。
2. **webdav 的 dotfiles 默认值**：`allow`（Finder 友好），fib 保留名永远 403；§4 表中默认值以此为准。
3. **每用户目录**：第一阶段（I238）。
4. **工作台向导**：做“一键共享目录”向导（I239）。
5. **默认值**：`disk_io_timeout` 30s、`max_locks` 10000（fib 的 `DefaultMaxLocks` 同为 10000）。
