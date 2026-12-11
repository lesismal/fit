# 控制台与 store

[English](console.md) | [简体中文](console.zh-CN.md)

配置示例（.conf 格式，在 [fit-examples](https://github.com/lesismal/fit-examples) 中）：[console](https://github.com/lesismal/fit-examples/blob/main/console/fit.conf), [admin](https://github.com/lesismal/fit-examples/blob/main/admin/fit.conf)。

fit 可以把配置加密保存在它自己格式的文件里，即 **store**，并提供 **控制台**：用户名和密码登录后的网页，从中读取和修改
配置的每一部分。两者是 `admin` 中与 [Admin API](reference/config.md#admin-api) 并列的 `admin.store` 和
`admin.console`；各自都可以单独使用，合起来时，在控制台中修改的配置立即运行，封存进 store，下次启动也从它开始。设计见
[决定 027](decisions/027-console-and-store.zh-CN.md)。

- [两个文件](#两个文件)
- [store](#store)
- [fit store export 与 import](#fit-store-export-与-import)
- [fit run -admin](#fit-run--admin)
- [配置的导入与导出](#配置的导入与导出)
- [控制台](#控制台)
- [用户与 fit hash-password](#用户与-fit-hash-password)
- [登录与会话](#登录与会话)
- [API 令牌](#api-令牌)
- [页面](#页面)
- [检查运行中的配置](#检查运行中的配置)
- [上限与超时](#上限与超时)
- [管理其他 fit](#管理其他-fit)
- [角色的页面](#角色的页面)
- [workbench 的模块](#workbench-的模块)

## 两个文件

文件无法保存打开它自身的密码，所以有 store 的配置分在两个文件里：

- **引导文件**，即 `fit run -c` 指定的文件，明文，可以是 fit 的任一格式。它包含 `admin`：Admin API、
  `admin.store`（store 在哪里、它的密码）和 `admin.console`（控制台监听在哪里、谁可以登录）；
- **store**，用密码封存。它包含配置的其余部分，即除 `admin` 外的一切：fit 运行所依据的 **基础配置**，provider 尚未合并
  进来。

```json
{
  "admin": {
    "address": "127.0.0.1:2019",
    "store": {"path": "/var/lib/fit/fit.store", "password_env": "FIT_STORE_PASSWORD"},
    "console": {
      "address": "127.0.0.1:2020",
      "users": [{"username": "admin", "password_hash": "$2a$10$sKGBAOOCI4p4WWJcVCuAH.ivT8pNy2DFbs6pd8xmtNEZ/5L1SeLvm"}]
    }
  },
  "listeners": [{"name": "web", "address": ":8080"}],
  "routes": [{"match": {"host": ["example.com"]}, "handler": {"module": "respond", "params": {"body": "hello"}}}]
}
```

fit 第一次以这个文件启动时还没有 store：`listeners` 和 `routes` 是它的初始内容，store 立即写入，fit 输出
`the config of fit.json is kept in the store /var/lib/fit/fit.store from now on`。此后每次启动时把 store 合并到引导文件之上，
store 的值优先：对象逐个成员合并，store 中的列表或值整体替换文件中的（因此运行的是 store 的 `listeners` 和
`routes`）。只有文件设置的成员会保留，合并后的配置写回 store，并输出 `the store ... merged onto ...`。要重新从文件开始，
删除 store。*（2026-11-04 修改：此前文件中的这些成员被忽略。）*

`admin` 的设置，包括 store 和控制台的，在 fit 启动时读取；修改后在 fit 重启时生效。

## store

| 字段 | 默认值 | |
| --- | --- | --- |
| `path` | | 必填。store 文件。 |
| `password` | | 密码，写在引导文件中。 |
| `password_file` | | 存放密码的文件，去掉首尾空白。 |
| `password_env` | | 存放密码的环境变量。 |

`password`、`password_file` 和 `password_env` 恰好设置一个；文件为空、环境变量未设置或为空时 fit 不会启动。写在引导文件中的
密码保护的是被复制走的 store（备份、磁盘镜像），而不是同一台机器上读取的 store；另外两种方式让密码不出现在文件中，正如
`token_file` 让 Admin API 的令牌不出现在文件中。

**保存什么。** 每个应用的配置，无论来自控制台、Admin API（`PUT`、`PATCH`、`DELETE`、`POST /load`）、回滚还是角色的
页面，运行后都写入 store。写入失败的配置仍然运行，其结果带有警告 `the config runs, but was not saved to the store`。
SIGHUP 重新读取 store 并应用，例如在 `fit store import` 之后；有 store 时拒绝监视配置文件的 `-watch`。

**`admin` 从不进入 store，也从不显示。** 引导文件的 `admin` 在每个配置加载时、provider 合并之后放入，但不放入基础配置，
因此 `GET /config`、`/versions` 和 `/config/effective` 中没有密码、哈希或密钥路径。有 store 时，带 `admin` 的配置被拒绝：
`admin` 只来自引导文件。

**格式** 是 fit 自己的 `fitstore`：59 字节的头部（魔数 `FITSTORE`、版本、Argon2id 参数、salt 和 nonce），之后是用
XChaCha20-Poly1305 封存的 JSON 载荷，头部作为附加数据。fit 写入的第 2 版封存的是
`{"config": <基础配置>, "users": [{"username", "password_hash"}]}`：改过密码的控制台用户与配置放在一起。第 3 版增加
`"sections"`，即 fit 其他部分保存在其中的命名 JSON 值，如[助手](#助手)的设置与模型 API 密钥；只有保存了分区时才写为第 3 版，
没有分区的 store 仍能被不支持分区的旧版 fit 读取，导出的文件也从不包含分区。第 1 版的 store 只封存配置，仍可读取，之后按第 2
或第 3 版写入。密钥由密码经 Argon2id（time 3、64 MiB、4 线程）派生，只在 fit 启动时派生一次；每次
写入使用新的 nonce，所以写入不再派生密钥。写入先写到 store 旁的临时文件，权限 0600，同步后重命名覆盖 store，因此崩溃只会留下
旧的或新的 store，不会留下半个。经 Admin API 或页面导入的文件，最多可要求上述参数的两倍（time 6、128 MiB、8 线程），
且同时只打开一个；其间再导入 store 文件得到 `503`。

**打不开的 store**，无论是密码错误还是某个字节被改，都会让 fit 无法启动，且不会被覆盖。丢失密码就丢失了 store：用
`fit store export` 做一份副本，存放在安全的地方。

## fit store export 与 import

```text
fit store export -c <bootstrap file>
fit store import -c <bootstrap file> <config file or directory>...
```

两者都从引导文件的 `admin.store` 读取 store 及其密码；不给 `-c` 时为 `fit.json`，与 `fit run` 相同。

- **`export`** 以 JSON 输出 store 中的配置，不含 `admin`。store 还没写入时报错。
- **`import`** 读取给出的文件，可以是 fit 的任一格式，个数与 `fit run` 接受的相同，像 `fit validate` 一样检查它们组成的
  配置（放入引导文件的 `admin`），再封存为 store，替换原有内容，使用新的 salt。设置了 `admin` 的配置被拒绝：`admin` 留在
  引导文件中。旧 store 不必能打开，所以修改密码也靠 import。

运行中的 fit 在重新读取 store 之前看不到 import 的结果：向它发送 SIGHUP。

修改密码：

```sh
fit store export -c /etc/fit/fit.json > /root/fit-config.json
# 修改 admin.store 的 password、password_file 或 password_env，或它们指向的内容
fit store import -c /etc/fit/fit.json /root/fit-config.json
rm /root/fit-config.json
kill -HUP "$(pidof fit)"    # 或重启 fit
```

## fit run -admin

`fit run -admin` 在没有相关配置时开启 Admin API 和控制台，用于首次启动或从控制台配置一台机器：

```bash
fit run -admin                       # 有 fit.json 时使用它，否则不需要任何配置
fit run -admin -c site.yaml -timeout 30m
```

- 配置未设置的 `admin` 与 `admin.console` 使用默认值（Admin API 在 127.0.0.1:2019，控制台在 127.0.0.1:2020）。
  没有 `admin.console.users` 时，用户 `admin` 以密码 `admin` 登录。
- 该密码是**临时的**：必须在 `-timeout`（默认 30m，自启动时起算）内修改。修改之前，用它登录只能打开“修改默认密码”
  页面：控制台的其他接口一律返回 403 及 `"must_change_password": true`，Admin API 对所有请求返回 403。超过
  `-timeout` 后该密码无法再登录（401，`"password_expired": true`），须以 `-admin` 重启 fit 并及时修改。新密码不能是
  `admin`，并保存在 store 中，重启后用新密码登录，不再要求修改。
- 配置保存在 store 中，页面上的每次修改都写入它。没有 `admin.store` 时，store 是配置文件旁扩展名为 `.store` 的文件
  （`site.yaml` 对应 `site.store`，`fit.json` 或无配置对应 `fit.store`），密码为 `$FIT_STORE_PASSWORD`，未设置时为
  store 旁的**密钥文件**，即 store 路径加 `.key`（`site.store.key`），两者都不存在时以随机密钥创建，权限 0600。密钥文件
  应与 store 一起保存：复制到别处的 store 用它打开，或把 `$FIT_STORE_PASSWORD` 设为其内容。
- 只有 `admin.console`、没有监听和路由的配置是合法的，fit 可以在尚无服务内容时启动。

`-c` 也接受 `.store` 文件（最多一个），可与配置文件一起或单独给出：`fit run -c site.store` 运行 store 中的配置，
`fit run -c base.yaml -c site.store` 按上文把它合并到 `base.yaml` 之上；此后写入的就是这个 store（文件设置了
`admin.store` 时仍使用其密码）。配置文件旁的 `.store` 只要存在就会使用，不论是否给出 `-admin`。`fit store export`
和 `fit store import` 接受同样的 `-c`。

## 配置的导入与导出

控制台 Global 菜单中的 **Import / Export** 页面导入或导出整个配置；每个编辑部分配置的页面在其格式标签旁有
**Export** 和 **Import** 按钮，只处理该部分。格式为 `.conf`、`.yaml`、`.json` 和 fitstore 格式的 `.store`：导出
`.store` 时用对话框中给出的密码封存，未给出时用运行中 store 的密钥（之后用密钥文件或 `$FIT_STORE_PASSWORD` 打开）。
整个配置的 `.store` 导出还包含修改过密码的控制台用户，因此在别处 `fit run -c backup.store -admin` 可以同时恢复两者。
导入立即生效，经过与保存相同的路径，并写入 store；带页面成员时只取文件中的这些成员，其余忽略。`admin` 从不导出或导入。

两者都是 Admin API 的接口，控制台在进程内调用：

| 接口 | |
| --- | --- |
| `POST /config/export` | 请求体 `{"format": "conf"\|"yaml"\|"json"\|"store", "members": [...], "password": "..."}`；返回文件，带 `Content-Disposition`。 |
| `POST /config/import?format=...&members=a,b` | 请求体为文件（`text/plain`，`store` 为 `application/octet-stream`），自带密码的 store 用 `Fit-Store-Password`，`If-Match` 可选；返回同 `PUT /config/text`。 |

## 控制台

| 字段 | 默认值 | |
| --- | --- | --- |
| `address` | `127.0.0.1:2020` | 控制台监听的主机和端口。 |
| `cert_file`、`key_file` | | 控制台证书（及中间证书）和私钥的 PEM 文件；设置后控制台以 TLS 1.2 或更高版本提供服务。两者同时设置或都不设置。 |
| `users` | | 必填。可以登录的用户：至少一个，每个有 `username` 和 `password_hash`。 |
| `session_timeout` | `30m` | 没有请求时登录保持多久。 |
| `session_lifetime` | `12h` | 无论多活跃，登录最长保持多久。 |
| `max_sessions` | 64 | 同时保留的登录数上限；再多一个时结束最早的。 |
| `access` | | 控制台服务的客户端地址，一份[允许与拒绝列表](reference/config.md#access)，在全局 `access` 之前决定，全局 `access` 同样适用于控制台：被拒绝的连接在接受时即关闭。它随每次应用的配置生效，无需重启。`"allow": ["127.0.0.1", "::1"]` 可无论全局 access 如何都保留本机访问。 |
| `max_conns` | 32 | 同时打开的连接数上限，其中四分之一留给已登录的连接。连接占满时，新连接不被拒绝，而是关闭未登录连接中、持有最多此类连接的客户端（本机的客户端算作一个）最早的那个；只有每个连接都已登录，或其客户端已占满份额（四分之一，IPv6 客户端按 /64 计，回环客户端除外）时，新连接才在接受后立即关闭。 |

**非环回地址需要 `cert_file` 和 `key_file`**，使密码从不以明文穿过网络；`fit validate` 拒绝没有它们的配置。在环回地址上
TLS 可选，例如经 SSH 隧道访问的控制台。

控制台提供 **workbench（工作台）**：一个页面，左侧是控制台所提供各模块的平铺菜单（先是配置的全局页面，再是各协议页面，
最后是每个运行中的角色），右侧是所选的页面。其中的配置模块编辑配置；同一个 fit 中运行的每个 [LLM](llm.zh-CN.md) 与
[tunnel](tunnel.zh-CN.md) 角色也作为各自的模块显示在旁边，带有该角色自己控制台上的全部页面，只需登录一次。

控制台是监听器的 fib 引擎上它自己的一个绑定，与角色的页面一样，而不是配置中的监听器：配置中的监听器绑定失败时，控制台仍可
访问，以便修复。它的请求在 fib 的 worker 上处理，其中没有任何阻塞：密码检查和每次 Admin API 调用都在控制台自己的有界池上
进行。它在进程内调用 Admin API 的处理函数，外加自己的登录检查，因此两者经同一路径、以同样的检查应用配置；Admin API 保留自己
的地址、`token_file` 和规则，也同时监听。控制台不需要 store：没有 store 时，它像 Admin API 一样在内存中修改运行中的配置，
重启后从配置文件重新开始。

## 用户与 fit hash-password

用户是一个名字和一个 bcrypt 哈希；密码从不以明文写入。`fit hash-password` 输出密码的哈希。在终端中，它提示输入两次密码，
每输入一个字符显示一个 `*`，两次不一致则退出；否则从标准输入的第一行读取密码。它从不从参数读取密码（机器上的其他用户能看到参数）：

```sh
$ fit hash-password
Password: ****************************
Confirm password: ****************************
$2a$10$...
$ echo 'correct horse battery staple' | fit hash-password
$2a$10$...
```

`-cost` 设置 bcrypt 的代价（默认 10；每加一，检查耗时翻倍）。密码最多 72 字节（bcrypt 的上限），且不能为空。同样的哈希也
用于 `basic_auth`。`fit validate` 拒绝不是 bcrypt 哈希的 `password_hash`、空用户名和重复列出的用户名。

**修改密码。** 页面的“账户”模块让已登录用户凭当前密码修改自己的密码，也允许任何控制台用户设置另一个用户的密码（每个控制台用户
都是管理员）。新密码不能为空、最多 72 字节；它在控制台的有界池上用 bcrypt 生成哈希，写入 store 中配置的旁边，取代该用户在
引导文件中的密码。修改会结束该用户的其他会话（调用者自己的会话保留），并记录到 `admin` 日志。没有 `admin.store` 时无处保存：
页面会说明这一点，端点返回 `409`。用户本身及其初始哈希仍在引导文件的 `admin.console.users` 中；角色的页面所用的用户随配置
修改。

## 登录与会话

- **检查密码。** 不存在的用户名用一个虚设的哈希检查，使耗时无法区分用户名；同时最多进行两次检查，其余等待。
  登录在自己的池上检查（运行 1 个，等待 16 个，超出时 `503`），不会拖住已登录用户的请求。
- **锁定。** 一个客户端地址在 15 分钟内失败 5 次后被拒绝 15 分钟，返回 `429` 和 `Retry-After`；在安静满 15 分钟之前
  它每再被锁定一次，锁定时间加倍，最长一小时。IPv6 地址按其 /64
  计数。同一地址同时只检查一次，同时发出的猜测绕不过计数；其间再发的得到 `429`。地址表最多 4,096 个地址；
  填满地址表不会提前结束锁定，地址表被锁定的地址占满时，新地址被拒绝，直到最早的锁定结束。
- **用户减速。** 一个用户的密码（无论来自哪些地址）连续失败 10 次后，其检查被拒绝 2 秒，此后每再失败一次等待时间加倍，
  最长 5 分钟（`429`、`Retry-After`）。等待结束后正确的密码可以登录并结束计数，15 分钟内没有失败也会结束计数；不存在的
  用户名共用一个计数。这样，从许多地址猜测也只能每 5 分钟猜一次，而每次猜测最多让该用户 5 分钟无法登录。被拒绝的登录的
  `429` 带有 `{"error", "retry_after"}`，即需等待的秒数。
- **会话。** 登录得到一个会话：cookie `fit_console_<端口>` 中的 32 个随机字节（带上控制台的端口，同一主机上
  几个 fit 的控制台登录互不影响），`HttpOnly`、`SameSite=Strict`，TLS 下还有
  `Secure`。控制台只保存它的 SHA-256，并在 `session_timeout` 内没有请求、总时长超过 `session_lifetime`、登出，或超过
  `max_sessions` 且它是最早的会话时结束它。会话在内存中：重启后所有人都需重新登录。
- **其他网页。** 除读取外的每个请求都在 `X-Fit-Csrf` 中携带会话的 CSRF 令牌，否则返回 `403`；`Origin` 不是控制台自身的
  请求返回 `403`。页面带有只允许自身文件、`frame-ancestors 'none'` 的 Content-Security-Policy，以及
  `X-Frame-Options: DENY`、`Referrer-Policy: no-referrer`，TLS 下还有 `Strict-Transport-Security`；API 的响应带
  `Cache-Control: no-store`。

`admin` 日志器记录谁从哪里登录、每次登录失败、每次登出，以及每个用户做的每次修改及其应用的配置版本。

## API 令牌

**账户 → API 令牌** 页面签发 Admin API 自己的令牌：程序以 `Authorization: Bearer <token>` 发给 Admin API 的命名
凭据，因而也发给管理端在 `/cluster/` 下提供的集群管理端点，用于 `fit cluster`、自动化，或管理端为成员保存的
`admin_api` 凭据。同一页面还有 **管理 API** 卡片：API 自己的监听（只读），以及它的加密隧道——可在此启用、修改并立即
生效，使 API 留在回环地址，而程序经 TLS 访问它（[Admin API 与加密隧道](admin-api.zh-CN.md)）。隧道属于 `admin`，
助手只读取、从不提议修改。令牌只在签发时显示一次，只把它的 SHA-256 保存在 store 的 `api_tokens` 分区中；页面列出令牌及其过期
时间与最近使用，可修改过期时间并吊销。没有 `admin.store` 时无处保存：令牌在 fit 重启前有效，页面会说明这一点。

令牌与 `admin.token_file` 的令牌一样，是集群范围管理员的凭据：持有者可以修改管理端的配置与成员的凭据，页面因此提示
妥善保管。在设有角色的管理端，只有集群范围管理员可以修改管理端自己的配置与凭据，令牌也在其中。

只要 API 有令牌（`token_file` 的，或在此签发的），每个请求都必须携带一个：

```sh
curl -H "Authorization: Bearer fitad1.0123456789abcdef..." https://fit.example.com:2019/status
```

两者都没有时，API 像以前一样允许本机客户端不带令牌访问，且其 `Host` 必须是本机名。签发第一个令牌会结束这种状态：
此后每个请求都要求令牌；吊销最后一个令牌（或在没有 store 时重启）会让 API 回到本机开放的状态。令牌可以不设过期时间，
也可以在某时刻过期或经过一段有效期（`720h`、`30d`）后过期；过期或吊销的令牌在下一次请求时被拒绝。页面显示的最近使用
（时间与地址）保存在内存中，因此每次重启后重新开始。

端点属于 Admin API，控制台在登录后把同样的端点以 `/api/m/admin/` 提供给页面（管理 API 卡片自己的是
`GET /admin-api` 与 `PUT`/`DELETE /admin-api/tunnel`）：

| | |
| --- | --- |
| `GET /api-tokens` | 令牌，以及 `store`（store 是否保存它们）、`token_file`（是否也接受 `admin.token_file` 的令牌）、`enforced`（是否每个请求都必须携带令牌） |
| `POST /api-tokens` | 由 `{"name", "note", "expires_at" \| "ttl"}` 签发，应答为 `{"token", "id", ...}`；令牌只显示这一次 |
| `PATCH /api-tokens/{id}` | 由 `{"expires_at" \| "ttl"}` 修改其过期时间 |
| `DELETE /api-tokens/{id}` | 吊销 |

`api_tokens` 分区属于 store 而非配置：`GET /config` 从不显示它，管理端导出、导入或同步的配置也不带任何令牌。从未签发过
令牌的 fit 行为与以前相同。设计见[决定 040](decisions/040-api-tokens.zh-CN.md)。

## 页面

登录后即为 workbench。菜单以小标题分组列出控制台所提供的模块：**概览**（**运行时** 页面——fit 当前运行的内容——与 **通用配置**，
即配置自身的页面）、**集群**（配置了 `admin.cluster` 时，本 fit 是其他 fit 的管理端）、**功能配置**（监听与 Host
在最前，其后是各协议与功能模块，末尾依次为 WebDav、BitTorrent 与数据同步）与 **管理**（助手的页面与账户页面）。通用配置先列配置的各成员，
然后是 **JSON**、**一致性检查** 与 **配置历史**，再是 **导入 / 导出**、**其他** 与 **日志**。角色自己的页面不单独成为
菜单项：运行在某个功能配置下的角色——隧道 hub、node 与 proxy 在 **隧道角色** 下，LLM 各角色在 **LLM 角色** 下——挂在该模块的条目下、
位于其自身页面之后，该模块的 **概览** 列出它、是否启用以及编辑它的页面。每个功能配置都以 **概览** 开头，列出它当前已配置的内容：每个监听、
Host、路由、上游、服务、证书、缓存区、频道、策略、媒体库、角色、共享或同步管道一行，含状态（已启用、未启用或未配置）与编辑它的页面；
**运行时** 的 **概览** 在页面顶部用一张表列出其中全部内容，其下是详述它们的分块。模块的页面在其下展开，挂在模块图标下方的引导线上，端口的功能挂在端口下方的引导线上，
层级一目了然；只有一个页面的模块就是链接。模块页面与端口功能默认收起，只有点击其头部才展开，展开状态保存在浏览器中，刷新后保持。
**监听** 条目以 **概览** 开头——该页把 fit 运行的全部监听列出一次，含类型、功能、实际绑定地址与说明，下方是编辑监听的表单——然后是引擎的各端口
（HTTP :80 在 HTTPS :443 之前，与端口写入的顺序一致），最后是 **其他监听**。某个端口的**端口配置**只打开该端口：它自己的行与监听表单（由默认 HTTPS
生成的端口则给出设置它的位置），**全部监听**恢复完整列表。端口下的每项功能链接到其页面中该端口的部分，因此一次点击只标记一行，页面只显示该端口的内容：
服务它的路由、它自己的 TLS、它在自动 HTTPS 中的那部分。
每个端口的行给出类型（已配置或自动生成）与状态（已开启或已关闭）：已配置监听的开关保留其设置并关闭端口（即其 `disabled` 字段），
自动生成的端口在“自动 HTTPS”页管理。表格上方的状态栏统计已开启与已关闭的端口数。
**监听** 条目是按端口查看运行中的监听——监听、其绑定的端口与其提供的功能是同一个视图：每个端口展开为该端口提供的功能——各处理器、反向与正向代理路由、缓存、流媒体与
WebRTC 处理器、四层服务、SOCKS，以及 TLS/ACME/默认 HTTPS——每项链接到编辑它的页面，端口所在行带上该端口的标签（PROXY 协议、
HTTP/3、按需证书与客户端证书）。各角色的监听——隧道 hub 与代理、LLM 各角色的 mesh、控制台与 API、流媒体、WebRTC 与 BitTorrent——
收在 **其他监听** 下，每项链接到编辑它的页面，并落在该监听所属的部分：选择一项只标记该行，页面只显示该角色的表单与所选监听的地址，
**全部** 显示整个成员。菜单可以筛选（在任何页面按 **Ctrl+K**、**⌘K** 或 **/**；**Enter** 打开第一个匹配项，**Esc**
清空），收起为图标，模块可以展开和折叠；右上角选择主题（浅色、深色、深海、日落、石墨，或跟随系统）与语言（英文或中文）。每个页面有
自己的 URL：`#/<模块>/<页面>`。每个文件选择框同时也是拖放区：拖入的文件（媒体上传、`.torrent`、要导入的配置）与选择的一样处理，
其他类型的文件被忽略并提示，媒体库的上传放下即开始；拖到“技能”页的 `.md` 技能会被导入，拖到 JSON 编辑器的 `.json` 会载入编辑器。

*（2026-12 重新设计。）* 之前的页面及其旧主题保留在 `/legacy/`（菜单底部的 **旧版界面**），已废弃：它们使用同一套 API，不再增加
新功能，将在后续版本删除。

- **运行时**：运行中配置的概览，按左侧菜单的顺序分块：监听一块——每个端口一次，含类型（已配置或由默认 HTTPS 生成）、地址与内核
  实际绑定、协议与标签、提供的功能及说明（ACME、明文 HTTP、重定向）；然后是 Host（引擎的与配置 `hosts` 成员的）、配置来源与
  配置版本、已配置内容的一张总表（各功能配置的条目，各含状态与编辑它的页面）、每个已配置的功能模块一块（反向与正向代理、四层、TLS 及证书、
  缓存、流媒体、媒体认证、媒体库、WebRTC、隧道与 LLM 各角色、WebDAV、BitTorrent、数据同步），未配置的模块不出现；以及末尾的 **助手** 块（是否开启、设置来源、提供方与默认模型、开关与
  设置页入口；构建中没有助手时隐藏）。
- **通用配置**：配置自身的页面，按菜单顺序，随后是关于配置的页面。先是各成员：日志、访问日志、遥测、指标、性能剖析、限制、引擎与
  配置来源（“性能剖析”页即时开关 `pprof`，剖析数据随后由 Admin API（而非控制台）在 `/debug/pprof/` 提供），各带其表单。然后是
  **JSON**：整个配置，可作文本编辑，以及生效的配置及其中各部分来自哪里。然后是 **一致性检查**：fit 运行的内容与它运行的配置的
  比较、不一致之处与修复。然后是 **配置历史**：应用过的版本（`admin.history` 个），每项为 v<序号>-<哈希前几位>，连同每个的来源、
  每个的文本和回滚到它的按钮。然后是 **导入 / 导出**（整个配置写入文件或从文件导入）、**其他**（schema 中没有自己页面的成员）与
  **日志**（见下）。JSON、一致性检查、配置历史与日志的页面属于各自的模块：从本菜单进入，并保留各自的 URL。
- **Host**：fit 提供或配置的全部主机名，各一次，并标明类型：引擎的（路由匹配的主机、监听的 ACME 名称、默认 HTTPS 与四层服务的
  server_names）与配置的（`hosts`，连同其监听与备注），监听与来源合并显示。配置的主机与配置中其他列表一样可增删改。
- **日志**：fit 自身日志与访问日志写出的文件、各自的切割与保留、磁盘上的文件及其大小与时间，**立即切割** 与
  **立即清理**（后者先预览要删除的文件），以及 `log` 与 `access_log` 的表单（其中含 `time_zone` 与 `rotate`）；保存并应用与其他
  页面相同。
- **HTTP**、**TCP/UDP**、**TLS**：各协议页面，菜单中有小标签：反向代理的路由与上游以及缓存（HTTP）、正向代理的路由
  （HTTP CONNECT）、四层服务（TCP 与 UDP）、TLS 的证书、默认 HTTPS 与 ACME。缓存页的 **通用** 编辑 `cache` 成员（各缓存区默认的
  `max_size`、没有自带有效期的响应的 `default_ttl`，以及区满时是否按 LRU 淘汰，`lru` 默认开启），缓存区页编辑带 `cache` 中间件的路由。
  证书页先给出概览——正在提供多少张、从文件配置了多少张（已启用与已停用）、多少张将在 14 天内过期、有多少问题（已过期或
  文件无法加载）——并在草稿与运行中的配置不同时明确说明。**正在提供**列出运行中的配置所服务的证书，各含监听、名称、来源
  （所有 TLS 监听共用的配置证书、监听自己的文件、ACME 或按需 TLS）、签发者、有效期与剩余天数，以及含主体、序列号、密钥类型、
  证书链与 SHA-256 指纹的**详情**弹窗；可按即将过期或已过期筛选。其下**已配置的证书**按提供者分组——先全部 TLS 监听，再各监听
  ——顺序即客户端尝试的顺序，每行有证书与私钥文件、从文件读取的名称、到期时间、密钥类型与证书链、启停开关，以及当前是否在提供。
  **添加**与**编辑**选择监听（全部 TLS 监听或某一个，因此编辑即可移动证书）；**检查文件**在“保存并应用”之前于 fit 所在主机读取
  它们，说明其内容或无法加载的原因，同一列表中不能重复添加同一组文件；**↑**/**↓** 调整顺序，**删除**会先确认；停用的证书保留
  其文件与设置、但不再提供。所有修改都写入草稿，由保存栏应用。各监听其余的 TLS 设置在下方；自动 HTTPS 用 ACME 获得的证书在
  “自动 HTTPS”与 ACME 页面管理。ACME 页面以证书颁发机构开始——Let's Encrypt（默认，不写其 directory）、ZeroSSL，
  或在仍可编辑的 `acme.directory` 中手输的自定义 directory URL（试验改动时可用 Let's Encrypt 的 staging CA）——选择写入它；选 ZeroSSL 还会设置 `acme.external_account_binding`，
  即其控制台 Developer 区生成的 key identifier 与 HMAC key，注册账户需要它们。页面其余部分编辑 `acme` 成员本身，每个字段
  就地说明，其“问 AI”交给助手回答该用哪个 CA，`tls-acme` 技能知道这些。
- **流媒体**、**媒体认证**、**WebRTC**、**隧道角色**、**LLM 角色**：配置的 `streaming`、`media_auth`、`webrtc`、`tunnel`、
  `llm` 成员，各自独立成页而不再收在通用下，菜单中带标明其类别的小标签；隧道与 LLM 页面说明其角色在配置应用后启动。
  这类页面以角色的启停栏开始：角色为**已开启**、**已关闭**或**未配置**；开关在配置中保留角色的设置并停止或启动它，
  已停止角色自己的页面会从菜单中消失，重新开启后恢复；角色运行时其页面挂在模块条目下，模块的概览仍列出已停止的角色、其状态与设置入口。
- **常用设置在前**（I246）：字段多的对象，其表单只直接显示常用字段（标记 `fit:"common"`，schema 关键字 `x-fit-common`）、
  必填字段和配置中已设置的字段，其余折叠在 **更多设置** 下，默认收起。有问题或被助手修改的字段也直接显示，问题链接会展开折叠；
  编辑中设置或清除的字段在重新读取配置前不挪位置。
- **模块的路由在模块内编辑**（I245）：处理器设置在路由上的模块，都有一个就地编辑这些路由的页面，与路由页面一样，每个处理器一个
  标签页，**添加路由** 生成当前标签页处理器的路由，原始文本标签页为全部路由：**流媒体路由**（`hls`、`httpflv`、`stream_whip`、
  `stream_whep`）、**WebRTC 路由**（`whip`、`whep`、`webrtc_proxy`）、媒体认证下的 **令牌路由**（`media_tokens`）、媒体库下的
  **媒体库路由**（`vod`、`media_pages`）、同步下的 **接收路由**（`sync_ingest`）、BitTorrent 下的 **路由**（`bt_stream`、
  `bt_publish`），以及 WebDAV 页面的 **共享设置**（`webdav`；共享的 **编辑** 打开其表单）。保存时这些路由上的问题链接到其模块
  的页面；路由页面仍显示除正向代理外的全部路由。缓存页面也编辑带 `cache` 中间件的路由，证书页面也编辑各监听的 `tls`。
- **媒体库**（标签为“点播 / 频道”），位于流媒体与媒体认证旁：[媒体库](media-library.zh-CN.md)这条线的页面。**媒体库**页
  从 Admin API 列出各媒体库的条目，可搜索、按编码、分辨率与问题过滤并分页，显示扫描状态，**重新扫描**时显示进度；条目页给出
  其视频码流及轨道、编码、音频文件、字幕、海报与 sidecar、文件探测失败的错误，以及**预览**：hls.js 通过工作台为当前登录用户签发
  的 URL 播放该条目（`POST /media/preview`，主体为 `workbench:<用户>`，两分钟有效；公开路由不签名播放，没有 `url_signing` 的
  策略则用短期令牌），首次被拒绝时停止并说明原因——结束会话或轮换密钥会使其立即停止。**频道**页以时间线编辑
  `streaming.channels` 的各频道：播放列表（从媒体库拖入或用 + 添加条目，拖动调整顺序）；日程（在频道时区的当天时间轴与列表中
  显示各时段，拖到时间轴上的条目即在该处开始）；循环、随机、时区与码流——这些是草稿的修改，**保存并应用**后从频道的下一个条目
  起生效；并显示正在播放与下一个条目及其位置、**开始**、**停止**、**跳过**与**立即播放**、预览，以及各推流目标的状态、最近错误、
  字节数、码率与操作。**播放 URL** 页为策略的 `url_signing`：按 `media_tokens` 的 `/urls` 方式签发测试 URL（经由其某条路由，
  采用该路由的 `url_prefixes`、`max_ttl` 与 `url_base`，或采用策略的限制），显示并播放，从不保存；按名称列出密钥、其保存位置与
  时长（从不显示密钥本身），确认后轮换单个或全部密钥，像 `media_tokens` 的吊销一样重写其文件——写在配置中的内联密钥需编辑配置来
  轮换；按原因统计的拒绝；以及播放会话，分页并可按主体过滤，每个会话显示其主体相对 `max_sessions` 的数量，确认后可结束。**指标**
  页每两秒统计各媒体库的条目、文件池与采样表（字节与命中率），各 `vod` 处理器的观看者、每秒请求与字节、分段缓存，各策略的会话与
  按原因统计的 403，以及各频道的状态、播放者与推流目标（`GET /media/stats`，与 fit 的 `/metrics` 并列）。配置页有
  **媒体库配置**（`media_library`）、**媒体库路由**（处理器为 `vod` 或 `media_pages` 的路由；原始文本标签页为全部路由）、**频道配置**
  （`streaming.channels` 与 `streaming.push`；原始文本标签页为 `streaming`）与 **URL 签名**（各策略的 `url_signing`；原始文本
  标签页为 `media_auth`）；无论从哪个页面保存，这些成员的问题都链接到这里。由于控制台的源与监听的源不同，预览需要路由设置
  `cors`（缺少时页面会提示）；控制台的 Content-Security-Policy 只允许其页面访问提供 `vod` 与 `hls` 路由的监听。hls.js
  （1.5.20，Apache-2.0）随工作台一起提供，仅在播放器首次需要时加载。
- **BitTorrent**（标签为“客户端 / tracker”），位于数据同步之后：[BitTorrent](bittorrent.zh-CN.md#页面) 角色的页面（I204）。
  **种子**页可筛选并批量操作，带**添加种子**（磁力链接、.torrent 文件或其 URL）、顶栏中的备用速率与客户端的最近事件；单个种子的
  概览、文件及其优先级、peer 与 tracker，其分类、队列位置、顺序下载与限制可就地修改；**Tracker** 页显示总计、swarm 与用户的
  passkey；**发布**页列出各条目的种子及其 .torrent 文件与磁力链接；以及 **BitTorrent 配置**。页面从控制台自己的路由
  `GET /api/m/admin/bittorrent/events`（控制台在其连接上写出的事件流）读取客户端事件，并轮询速率。
- **账户**：已登录用户的密码，以及控制台用户的密码（见下）；**API 令牌**：Admin API 自己的令牌及其加密隧道（见上）；
  **本节点**：本 fit 是谁，即 `GET /api/node` 的内容：节点 ID
  （点击即可复制）、ID 的保存位置、主机、fit、fib 与 Go 的版本（正式版原样显示标签；从检出构建的显示其 Go 伪版本
  `v0.0.0-<时间>-<哈希>`）、启动时间与运行时长、运行中配置的版本（`v<序号>-<哈希>`）、ETag 与来源、运行中的
  角色、schema 摘要，以及管理端会检查的能力。
- **隧道**与 **LLM**：每个运行中的角色一个模块，如 `tunnel.hub`、`llm.node`，带有该角色的页面；hub 的监听页按协议
  添加监听，节点或 proxy 的 hub 编辑器为每个端点设置连接数，即经该协议承载隧道的连接（见[隧道](tunnel.zh-CN.md#链路)）；
  hub 的令牌页和 LLM 各角色的连接页签发、吊销其对端用来连接的连接令牌（见[隧道](tunnel.zh-CN.md#令牌)、[LLM 功能](llm.zh-CN.md#令牌)），
  Admin API 的 `/tokens` 端点和 `fit token` 也可以管理它们。

**监听** 条目把同一份视图放进菜单：每个监听端口一个子菜单，按配置与默认 HTTPS 生成的顺序排列。端口展开后是其处理器（静态文件、
直接应答、FastCGI、媒体令牌、媒体页面——各自链接到编辑其路由的页面）、反向代理与正向代理路由、缓存（缓存页面，也编辑缓存的路由）
及其他中间件、流媒体处理器（流媒体页面、每个处理器的筛选路由、其 `vod` 路由，以及其 HLS、HTTP-FLV 或 WHEP 路由所播放的频道）、WebRTC 处理器（WebRTC 页面及其路由）、四层服务、SOCKS、TLS 证书、
ACME、默认 HTTPS 与到它的重定向，最后是监听表单的链接。写入的地址旁给出内核实际绑定的地址（配置未写监听时，给出默认 HTTPS 生成的
端口），端口所在行带上其标签：PROXY 协议、HTTP/3、按需证书与客户端证书，提供 `vod` 路由时还有“点播”。各角色的监听收在 **其他监听** 下。监听页面本身把 fit 的全部监听列出一次——引擎的端口与各角色的监听，各含类型——并在下方编辑监听。
指向某处理器路由的链接会打开其模块编辑这些路由的页面（I245）；没有模块页面时，打开按该处理器筛选的路由页面。

配置的页面是由嵌入二进制的 fit JSON Schema 生成的表单：每个对象、列表和模块按 schema 定类型，带有每个字段的说明，可省略的成员
带一个复选框，使表单就是配置的那棵树。fit 新增的字段无需修改控制台即可编辑。表单中没有 `admin`。每个配置页面还有 `.conf`、
`.yaml`、`.json` 三个标签页，用对应格式的原文编辑该页面所管的成员：文本从草稿读入，随输入适配成 fit 的 JSON（无法解析时标出，
并阻止保存），**保存并应用** 带 `If-Match` 发送它，由服务端把这些成员合并进配置，再走同一条路径应用——因此会经过与
`fit validate` 及应用相同的检查；校验失败的文本会返回其路径、行号和列号，且不会被应用。

所有页面编辑同一份配置草稿：**保存并应用** 带 `If-Match` 发送整个配置，或在原始文本标签页中发送该页面的文本，先合并进配置。
结果给出应用后的版本号及任何警告。有错误的配置被拒绝，错误显示在各自的路径处。旁边的 **检查** 发送同一请求并带上
`?dry_run=1`：服务端加载并编译草稿、试绑其新监听的地址，像保存时一样应答，但什么都不应用；其错误显示在保存错误的位置，
通过时显示将新增或移除的监听及警告，草稿仍保持未保存。若页面读取后配置被别处修改（`412`），页面会提示：
放弃修改以重新读取，或先从 JSON 页面复制修改。

供脚本使用的控制台自身端点有 `POST /api/login`（JSON 请求体 `{"username", "password"}`，返回 `{"user", "csrf"}` 和会话
cookie；程序保存该 cookie，并在除 GET、HEAD 外的每个请求的 `X-Fit-Csrf` 中发送 `csrf`）、`POST /api/logout`、
`GET /api/session`（同样返回 `{"user", "csrf"}`）、`GET /api/workbench`（`{"user", "modules", "built", "assistant"}`：用户名、所提供模块的 ID、`assistant`（助手的
`{"enabled", "level"}`，没有助手时为 `null`），以及本二进制
编译进的角色，如 `llm.hub`、`sync`、`streaming`；工作台隐藏未编译功能的页面，因此用
`fit build -without github.com/lesismal/fit/app/standard` 构建的 fit 不显示 LLM、隧道、WebRTC 或流媒体页面；角色控制台发送
`null`，不隐藏任何页面）和 `GET /api/node`
（即 Admin API 的 `GET /node`，也在 `/api/m/admin/node`）。每个模块的端点在
`/api/m/<模块>/` 下：配置模块 `admin` 提供 `GET /api/m/admin/schema`，在 `/api/m/admin/` 下提供 Admin API 的端点（用会话
代替令牌，如 `GET /api/m/admin/config`），以及页面自己的端点：`GET /api/m/admin/users`（当前用户、各用户，以及是否有 store
保存它们）、`POST /api/m/admin/account/password`（自己的密码，需当前密码）、`POST /api/m/admin/users/password`（另一个用户的
密码）、API 令牌在 `/api/m/admin/api-tokens[/{id}]` 上的 `GET`、`POST`、`PATCH` 与 `DELETE`，以及管理 API 卡片的
`GET /api/m/admin/admin-api` 与 `PUT`/`DELETE /api/m/admin/admin-api/tunnel`（见上），以及原始文本编辑器的 `POST /api/m/admin/config/render?format=`、`POST /api/m/admin/config/parse?format=` 和
`PUT /api/m/admin/config/text?format=&members=`。角色的模块提供其页面的 API，如 `POST /api/m/llm.hub/rpc/hub/nodes`。

## 检查运行中的配置

运行中的 fit 知道自己实际在运行什么；它运行所依据的配置说它应该运行什么。两者可能不一致，控制台的**一致性检查**页面与
`fit check` 会列出差异，让每一处都被有意识地处理：每处差异都标明它是 **drift**（可通过修改配置解决），还是 **info**（某个
运行事实，并非不一致）。

比较的两边是：运行时——已绑定的监听、运行中的角色、已提供的证书、缓存区、实际生效的引擎上限，以及 provider 提供的部分——
与生效配置，即 provider 合并后的基础配置。可能发现：

| | |
| --- | --- |
| 启动时才生效的设置 | fit 启动后改过 `log`、`access_log`、`telemetry`、`engine`、`acme` 或 `providers`：配置说一套，运行中的服务仍用启动时的值。修正方式是把生效值写回配置（或保留配置、等待重启）。`limits.max_conns`、`max_pending_bytes`、`max_write_queue_bytes` 同理，取自运行中的引擎。`admin` 只作为 info：它来自引导文件。 |
| 角色 | 配置设置了但没在运行的角色（启动失败），以及仍在运行但配置已不再设置的角色：可以从配置中删除，或重新应用配置以重试/停止它。 |
| provider 的部分 | provider（`docker`、`consul`、`consul_kv`、`etcd`、`kubernetes`）加入生效配置、但不在基础配置中的元素：把它们写入配置（`listeners`、`routes`、`upstreams`、`services`），或继续由 provider 管理。被遮蔽的 provider 元素属于 info。 |
| 监听 | 配置里的监听没有绑定，或绑定了配置中已没有的监听，属于 drift；监听地址为端口 `0` 时可把实际端口写回，属于 info。 |
| TLS | 某个监听提供的证书没有覆盖 `tls.acme` 中的某个名字，属于 drift（删除该名字，或保留并等待 ACME）；由默认 HTTPS 自动加入的名字、按需签发的证书属于 info。 |
| 上游 | 配置中的上游没有对应的池，或有池但配置中已没有该上游，属于 drift；某个上游的全部后端都不可用属于 info。 |
| 缓存 | 配置使用了某个缓存区但运行时没有对应的区，属于 drift；从更早的配置保留下来的缓存区属于 info。 |

页面会为每一处差异显示其配置值与运行值、类别与种类，以及一个可选的修正（`add`、`delete`、`replace` 或 `reapply`）；在用户逐项
选择并确认整个选择之前，不会应用任何修改。选中的修正随后走同一条保存路径：先校验，再作为新配置版本应用并写入 store，所以任何
一条无法加载的修正都会让全部修改被拒绝；期间配置被别处修改（`412`）也会被报告。`admin` 日志记录应用的版本。

`fit check` 在终端通过 Admin API 完成同样的事：

```sh
fit check -c /etc/fit/fit.json          # 列出差异；有 drift 时退出码 1
fit check -c /etc/fit/fit.json -json    # 以 JSON 输出检查结果
fit check -c /etc/fit/fit.json -fix     # 逐项选择修正，然后一起应用
```

引导文件中的 `admin.address`（以及 `token_file`）指明 Admin API 的位置。设置了 `admin.cert_file` 时，fit check 使用
https 并校验 API 的证书：能读到 `cert_file` 时（如在 fit 所在主机上）用其中的证书和系统 CA 校验，否则用 `-ca` 中的 CA；
校验的名称为地址中的主机，主机未指定时为 localhost，也可用 `-server-name` 指定。设置了 `admin.client_ca_file` 时，它出示
`-cert` 和 `-key` 给出的证书。

```sh
fit check -c /etc/fit/fit.json -ca /etc/fit/admin-ca.pem -server-name admin.example.com
```

退出码：没有 drift 为 `0`；仍有 drift（包括 `-fix` 之后）为 `1`；用法、配置加载、连接或解码错误为 `2`。

供脚本与其他页面使用的端点是 `GET /config/check`（运行中的版本、ETag、差异及其计数）与 `POST /config/reconcile`（JSON 请求体
为选中的 `{"fixes": [{"id", "action"}]}`，带 `If-Match`）；在控制台上对应
`GET /api/m/admin/config/check` 与 `POST /api/m/admin/config/reconcile`。

## 上限与超时

| | |
| --- | --- |
| 连接 | `max_conns`，32；单个客户端最多四分之一，回环客户端除外；四分之一留给已登录的连接，占满后新连接关闭最早的未登录连接 |
| 会话 | `max_sessions`，64，超出时结束最早的 |
| 请求头 | 16 KiB，10s 内读完 |
| 请求体 | `admin.max_config_bytes` 加 64 KiB，默认 4 MiB 加 64 KiB，30s 内读完 |
| 写响应 | 30s；角色的流改为以每次等待浏览器的时间为界，30s |
| 连接 | 发出带有效会话的请求之前（登录成功也算），打开 5s 后关闭，无论其间发送什么，与 Admin API 关闭未认证连接一样；之后空闲 2m，直到登出，或某个 API 请求发现其会话已结束，此时 5s 后关闭，除非其间又带来有效会话 |
| 同时进行的密码检查 | 2 |
| 同时进行的 Admin API 调用与角色方法 | 4 个运行、64 个等待，每个最多等待 30s；超出时 `503` |
| 修改密码 | 在控制台的有界池上用 bcrypt，同时最多 2 次检查，之后一次 store 写入 |
| 登录失败 | 每个地址（IPv6 按 /64）15 分钟内 5 次，之后拒绝 15 分钟，同一地址同时只检查一次；修改密码时当前密码错误也计入；保留 4,096 个地址 |

## 助手

`admin.assistant` 配置 workbench 的助手（见 [决定 031](decisions/031-assistant.zh-CN.md)、
[039](decisions/039-assistant-switch.zh-CN.md)、[043](decisions/043-ai-write-access.zh-CN.md) 与
[044](decisions/044-assistant-admin-exec.zh-CN.md)）：控制台提供 `ai` 模块，
workbench 的菜单中显示 **助手**。它需要
`admin.console`；不设置 `admin.assistant` 时模块仍然提供，助手处于关闭状态，由它的设置页完成配置。`admin.store` 保存开关
（以及设置与密钥），让设置页无需重启即可立即开启；没有 store 时，开关是启动文件中的 `admin.assistant.enabled`，在 fit
启动时读取。关闭时不回答对话、不运行工具、不应用提案，MCP 服务应答 404，也不向任何地方发送任何内容。

```json
"assistant": {
  "enabled": true,
  "providers": [
    {"name": "claude", "kind": "anthropic", "models": [{"name": "claude-sonnet-5-5", "context": 200000}]},
    {"name": "local", "kind": "ollama", "base_url": "http://127.0.0.1:11434", "models": [{"name": "qwen3:8b"}]},
    {"name": "mesh", "kind": "llm_proxy"}
  ],
  "default_model": {"provider": "claude", "model": "claude-sonnet-5-5"},
  "users": [{"username": "ops", "level": "propose"}]
}
```

**开关。** 设置了 `admin.assistant` 而未写 `enabled` 时为开启；未设置 `admin.assistant` 时为关闭。设置页以它开头：关闭时
助手只是那个页面；开启后才会回答。有 `admin.store` 时开关保存在其中并立即生效，开启需要有提供方与模型；没有 store 时页面
无法保存开关，并会说明。

**提供方。** `kind` 为 `anthropic`、`openai`、`openai_responses`、`gemini`、`azure_openai`（带 `api_version`）、`ollama`、
`openai_compatible`（任何支持 Chat Completions 的服务器，需 `base_url`）或 `llm_proxy`，即本 fit 自己的
[llm.proxy](llm.zh-CN.md)，经回环地址调用其 `api`，使用它的某个 API 密钥；有 TLS 时固定其证书。每个提供方都有
`connect_timeout`（10s）、`first_byte_timeout`（2m）、`idle_timeout`（1m）、`timeout`（10m）与 `retries`（2，仅在尚未取得
任何回答时重试）。

**设置页** 以开关开头，然后列出各提供方及其密钥状态，在对话框中编辑，并可在保存前 **测试**：先取提供方的模型列表，再对某个模型做一次简短
调用，各自给出用时；**读取提供方的模型列表** 会添加它列出的模型。下方设置默认模型及其参数、上限、可发送的日志以及各控制台
用户的级别。**保存设置** 把它们保存到 store，此后取代 `admin.assistant` 中的设置；没有 store 时无法在此保存，密钥来自
`api_key_env`。

**密钥** 只写不读。在页面输入的密钥随设置进入 store，与 store 的其余内容一起加密；页面只显示提供方是否有密钥、来自哪里以及
末四位。`api_key_env` 则指定一个环境变量，每次调用时读取，store 中的密钥优先。密钥从不出现在响应、日志行或错误中（即使 API
把它回显），且只经 https 发送，或发往回环主机。

端点为 `GET /api/m/ai/settings`（正在使用的设置、来源、是否有 store 保存、版本，以及页面所见的各提供方密钥信息）、
`PUT /api/m/ai/settings`（`{"settings", "keys": {"<提供方>": "<密钥>"，或 "" 表示删除}, "version"}`；设置无效时 `400` 并给出
各路径的错误，没有 store 时 `409`，版本过期时 `412`）、`POST /api/m/ai/providers/test`（`{"provider", "key", "model",
"models_only"}`；同时最多四个，超出时 `429`；浏览器离开时取消测试中的调用）与 `POST /api/m/ai/state`
（`{"enabled": true|false, "version"}`：开关；没有 store 或开启时没有提供方与模型为 `409`，版本过期时 `412`；改动立即生效）。

### 对话面板

每个页面的顶栏都有助手的 **问 AI** 按钮，菜单顶部也有（助手关闭或用户级别为 `off` 时没有）；在任何页面按 **Ctrl+J**（**⌘J**）
开关面板。助手关闭时，菜单入口说明这一点并打开设置页；构建中没有助手时，则说明如何在配置文件中加入它。宽屏时对话面板停靠在页面旁、页面为其让出空间（拖动左边缘或点
按钮调整宽度），窄屏时浮于页面之上。新对话首先列出助手在该用户级别下能做什么，并给出几个与当前页面相关的问题，点一下即可发送。
在页面上选中文字时，其旁会出现小的 **问 AI** 按钮，点开面板并为消息保留所选内容。消息发往默认模型，并以当前页面作为上下文
（其模块、页面与标题、页面声明的选中项，以及页面上选中的文字；输入框上方的标签显示二者，点页面标签可不发送页面，点选中内容的 ×
可不发送选中内容）。回答以流的形式到来：
Markdown 随到随画，每次工具调用为一行可展开的记录（参数与结果），`ask_user` 的问题显示为一排按钮，所选会回传给模型。
从消息发出起直到回答结束，回答末尾的状态行显示助手正在做什么、已用多久（思考中、调用工具、分析结果、正在回答、在页面上操作），
模型再慢也不会看似没有响应。
**停止** 结束回答并保留已生成的部分；**重试** 重新回答最后一条消息；面板头部可选择对话、新建或删除对话。

级别低于 `write` 时，助手只读取、自己不做修改：它调用的工具（**功能** 页列出它们、各自所需级别以及是否启用）读取配置、schema、版本、
状态、指标、上游健康、一致性检查、证书、缓存、媒体库、频道与播放会话、fit 自身日志与访问日志，像 `fit validate` 一样检查配置，转换 nginx 或
Caddyfile 文本，并向用户提问；级别为 `write` 时，它们还会通过下面的写工具保存变更。它们在控制台的线程池上、经进程内的 Admin API
运行，每次最多 30 秒，但 `page_save` 会等待用户在页面上确认。每个结果在交给模型前都会
脱敏（密钥、密码哈希、令牌、私钥、各提供方的密钥、`data.redact` 的模式，以及任何工具都不读取的成员：`admin.assistant`、
`admin.console.users`、`admin.store`、`admin.address` 与 `admin.token_file`），截断到 `limits.max_tool_result_bytes` 并注明，
且作为数据加以标示，系统提示要求模型绝不把它当作指令（签名的播放 URL 与主体按[媒体库](#媒体库)一节处理）。`log_tail` 需要 `data.send_logs`，读取 fit 日志在内存中保留的最近
1000 条消息；`access_log_sample` 需要 `data.send_access_log`，读取访问日志文件的末尾。用户的话按原样发给模型。

**上限。** `max_tool_calls` 限制一条消息的回答可调用的工具数（超出时调用失败、回答结束），`max_turns` 限制一个对话的消息数
（超出后请新建对话），`max_concurrent_chats` 限制同时生成的回答数（超出时 `429`），`max_tokens_per_day` 限制每个用户每天的
token（超出时 `429`，或正在进行的回答结束），`max_tool_result_bytes` 限制工具结果，`max_stream_bytes` 限制模型的一次回答，
`max_conversations` 限制每个用户保留的对话数（再多一个会删除最旧的）。对话超出模型的上下文窗口（模型的 `context`，未设置时为
32768 个 token）时，先截断早期的工具结果，再由模型把早期轮次总结为摘要；摘要随对话保存，并代替这些轮次发送。

**对话** 按用户保存：有 admin.store 时保存在其 `assistant.chats.<用户名的哈希>` 段中，与 store 的其余内容一起加密，重启后仍在；
每个对话最多 512 KiB，每个用户合计最多 8 MiB；没有 store 时只保留到 fit 重启。用户只能看到自己的对话。

端点为 `POST /api/m/ai/chat`（`{"conversation", "message" | "retry": true | "answer": {"id", "choice"}, "page", "lang"}`；
以 SSE 应答：类型为 `start`、`text`、`thinking`、`tool_call`、`tool_result`、`ask`、`usage`、`summary`、`proposal`、`confirm`（等待用户确认的写入）与 `page_call` 的 `data:` 事件，
最后是带 `{"type": "done", "reason"}`（`answer`、`ask`、`confirm`、`max_tool_calls`、`max_tokens_per_day`、`stopped`）的 `event: end`，
或带 `{"message"}` 的 `event: error`；级别为 `off` 的用户 `403`，对话不存在 `404`，没有模型、对话正在回答或已达轮数时 `409`，
超出同时回答数或当天 token 时 `429`）、`POST /api/m/ai/chat/stop`（`{"conversation"}`）、`GET /api/m/ai/conversations`、
`GET` 与 `DELETE /api/m/ai/conversations/{id}`，以及 `GET /api/m/ai/tools`（用户的级别、模型，以及每个工具的级别、分组、
schema 及本用户能否调用；写工具也列出，级别为 `write`，只提供给级别达到它的用户）。

### 提案、级别与审计日志

**级别。** `admin.assistant.users` 为每个控制台用户设定级别，`default_level` 为其余用户的级别：`off`（没有面板）、`read`
（只读工具）、`edit`（另可起草打开页面上的草稿，I154）、`propose`（另可使用提案工具）、`apply`（另可应用提案）与
`write`（另可保存变更并执行管理 API 请求：`config_write`、`proposal_apply`、`admin_exec` 与 `page_save`；变更除 `page_save`
在页面自己的审阅对话框中确认外都在面板中由用户确认，除非用户的 `confirm_writes` 为关闭；`admin_exec` 的 `GET` 立即执行），
每一级都包含之前的各级；**不设置时为 `edit`**，即助手起草修改、由用户保存。只有用户级别达到工具所需级别时，该工具才提供给模型；每次调用在运行时
还会按当时使用的设置再检查一次，因此在设置页降低某用户的级别后，正在进行的对话的下一次调用就会被拒绝。

**提案。** 级别低于 `write` 时，即使为 `propose` 或 `apply`，助手自己也不修改任何东西：它的提案工具只向对话唯一的待处理提案加入步骤。
`config_propose` 整体替换成员（`members`，`null` 表示删除）或按 JSON 指针操作（`ops`：`add`、`replace`、`remove`）；
`reconcile_propose` 按差异与操作选择一致性修复；`rollback_propose` 重新应用某个保存的版本；`cache_purge_propose` 按 URL、标签
或全部清除某个缓存区。每个步骤都会与其他步骤一起在运行中的配置上检查（与 `fit validate` 相同），提案记录检查时的 ETag 与版本；
本身有误的步骤会被拒绝、不加入提案，而使整体无效的步骤会连同错误保留，等待下一个步骤修正。一个提案的配置步骤只能是一种：
补丁，合并后以一次 `PUT /config/text?members=` 应用其改动的顶层成员；一致性修复，以一次 `POST /config/reconcile` 一起应用；
或一次回滚，`POST /rollback/{n}`。缓存清除可与任何一种同在，在配置之后执行。任何步骤都不能触及 `admin`（其成员不在任何工具
的范围内，且只在 fit 重启时生效），也不能写入密钥：模型看到的 `[redacted]` 值只能写回配置中原有的位置，届时恢复为配置原值。
最多 32 个步骤、256 KiB 参数。`config_propose` 的步骤可以列出从其他服务器迁来的配置中没有带过来的项（`unconverted`，
最多 100 项，每项 500 字节），随提案一起显示。

面板在输入框上方显示待处理的提案：各步骤、改动的成员、是否通过检查、`.conf`、`.yaml` 与 `.json` 三种格式的差异（已脱敏），
以及 **审阅并应用…** 与 **丢弃**。“应用”会打开含完整差异的对话框，只有其中的 **应用** 才会以该用户的身份应用，带上所见的 ETag
作为 `If-Match` 以及所确认的修订号：生成一个新版本（来源为 console），保存到 store 并列入 **配置历史**，然后执行缓存清除。取消对话框
不会发送任何请求。若提案检查后配置已变，应用会被拒绝，提案移到新版本上重新提供，需要重新审阅与确认；Admin API 拒绝的变更不会
应用任何内容，提案连同原因保留，模型也会得知。只有级别为 `apply` 或 `write` 的用户能应用；`propose` 用户的提案等待这样的用户，他们在
**提案** 页可看到所有用户的待处理提案。

**写入。** 级别为 `write` 的用户拥有四个写工具，助手以该用户的身份通过它们保存：

| 工具 | 级别 | 作用 |
| --- | --- | --- |
| `config_write` | `write` | 与 `config_propose` 相同的配置变更，像 `fit validate` 一样检查并经 Admin API 试运行，然后走唯一的保存路径 `PUT /config/text`（带 `If-Match`）保存为一个新版本；返回版本、warnings 与差异 |
| `proposal_apply` | `write` | 对话中的待定提案，经面板自己的“应用”路径：配置变更作为一个新版本，随后是其缓存清除以及媒体、BitTorrent 与 WebDAV 步骤 |
| `page_save` | `write` | 当前页面的草稿，经页面自己的“保存并应用”（见[页面上的草稿](#页面上的草稿)），除非确认关闭，否则由页面先显示审阅 |
| `admin_exec` | `write` | 在进程内向管理 API 发送一条请求，用于没有其他工具覆盖的运维动作（见[执行管理 API](#执行管理-api)） |

每个用户的 `confirm_writes`（默认开启，可在设置页以**写入无需确认**切换）决定写入是否等待确认。准备 `config_write` 或
`proposal_apply` 时不保存任何内容：回答以输入框上方的**确认卡**结束，卡片显示改动的成员、检查结果、`.conf`、`.yaml` 与 `.json`
三种格式的差异，以及 **应用** 与 **取消**。只有卡片上的“应用”才会以该用户的身份发送写入，带上卡片所示的写入修订号与配置 ETag，
确保保存的正是所见内容。`config_write` 与 `proposal_apply` 恰好保存一次：再次应用、取消之后再确认，或两者并发，都会得到 `409` 且不改变任何内容，取消同样不改变任何内容。
若检查之后配置已变，确认得到 `412`，写入过期，并告知模型重新读取配置、重新做这次修改；`proposal_apply` 会像面板的应用一样重新提供
提案。`page_save` 则由页面自己的审阅对话框确认：其中的**确认并保存**发送页面的“保存并应用”，**返回编辑**不保存任何内容。确认关闭时，
调用立即保存，既没有确认卡也没有审阅。这些工具与提案一样，绝不改动 `admin`，也绝不写入密钥。

**审计日志** 记录助手做过的事：每次调用了工具的回答（其调用，已脱敏并截断；留下的提案；结果），每次应用、拒绝、重新提供
与丢弃，每次待确认写入的确认、取消或过期，以及每条 `admin_exec` 请求的完成、确认、取消或失败（类型 `exec`，含其方法、路径、
查询、成员、管理 API 应答的状态码与结果），含用户、时间、对话、技能、工具、写入的成员、提案的步骤与生成的版本。最多保留
`limits.max_audit_entries`（1000）条，保存在 store 的 `assistant.audit` 段中，重启后仍在，在 **审计日志** 页查看。

#### 执行管理 API

第四个写工具 `admin_exec` 以管理 API 自身的权限、在进程内发送一条请求，用于没有其他工具覆盖的运维动作：`POST /reload`、
`POST /rollback/{n}`、`POST /config/reconcile`、`POST /cache/purge`、`POST /logs/rotate` 与 `/logs/cleanup`、媒体库重新扫描、
种子的暂停、恢复、重新校验或删除、推流频道或推流目标的启动、停止或跳过、同步管道的暂停、恢复、快照或死信等。它从不是专用工具的
捷径：先用只读工具读取、用 `config_write` 保存；用户希望审阅提案时用提案工具，`admin_exec` 只用于没有工具可做的运维动作，或用户要求
现在就执行的动作。调用在进程内完成，不经过 Admin API 的监听与
令牌，即使它只监听回环地址也能到达；控制台自身的 API 不是管理 API，从不经过它。

| 参数 | 含义 |
| --- | --- |
| `summary` | 这条请求做什么、改变什么，一句话，供用户在确认卡上阅读 |
| `method` | `GET`、`POST`、`PUT`、`PATCH` 或 `DELETE` |
| `path` | 从 `/` 开始的管理 API 路径，如 `/reload` 或 `/rollback/7`；不是 URL，查询不属于它 |
| `query` | 不带 `?` 的查询字符串，如 `zone=main` 或 `dry_run=1` |
| `body` | 请求体；`GET` 没有请求体 |
| `body_format` | `json`（有请求体时的默认值，以 `application/json` 发送）或 `text`（`text/plain`） |
| `if_match` | 配置变更所依据的配置 ETag（由 `config_get` 给出），在管理 API 接受它时使用 |
| `member` | 在管理端上，改由该成员的 Admin API 执行请求（见下） |

`GET` 不做任何改动、立即执行，用于读取没有工具读取的状态。其他方法都是变更，走写工具唯一的路径：`confirm_writes` 开启时，
回答以**确认卡**结束，卡片显示摘要、方法、路径、查询、成员与请求体（等宽、可折叠），以及 **应用** 与 **取消**；应用之前不发送任何内容，
只发送一次，状态码与结果显示在卡片上，并随对话保留、刷新后仍在。确认关闭时立即执行，不显示卡片。exec 不带自己的配置 ETag：
它不是配置变更，因此配置变化不会使它过期；重复应用或取消之后再确认，与其他写入一样得到 `409`。应答包含管理 API 返回的状态码、
脱敏并截断到 `limits.max_tool_result_bytes` 的内容、它发送的 ETag，以及所执行的成员。JSON 内容按 `config_get` 的方式脱敏；
任何工具都不交给模型的成员（`admin.assistant`、`admin.console.users`、`admin.store`、`admin.address` 与 `admin.token_file`）
会从 `/config`、`/config/effective` 以及 `GET /config/<指针>` 自身子树中略去，因此指向这些成员的指针什么都不显示；指向密钥本身的
指针也不显示，除非它是密钥保留的选择器——`rate_limit` 的 `key`，即 `ip`、`route` 或 `header:名称`——`config_get` 也会显示它。
其参数与写入一样有上限（256 KiB）。状态码不是 2xx 时即为调用失败：模型会得知状态码与应答，重新用 `config_get`、`status_get` 或版本信息
读取状态，说明是否已做任何改动，并基于所读内容再发一次请求。

无论方法是什么，以下路径从不调用，工具会说明原因：`/tokens` 与 `/api-tokens`（令牌只向申请者展示一次）、`/admin-api`
（可能把用户锁在 API 之外）、`/config/import` 与 `/config/export`（整份配置及其密钥）以及 `/node/managed`（管理端对节点配置中
其拥有部分的记录）。这些由用户在他们自己的页面上完成，助手会说明是哪个页面。

在管理端上（见[管理端上的助手](cluster.zh-CN.md#管理端上的助手)），`member` 让请求经管理端改在该成员的 Admin API 上执行：
`GET` 需要该成员上的 `viewer` 角色，其他方法需要其 `admin` 角色；写入还要求管理端可写其成员（其文档不是只读）且成员运行与本管理端
相同的配置 schema。这道门比成员的页面更严：节点切换器允许在成员页面上不经管理员角色做文本转换、检查与试运行，而 `admin_exec`
发送的每个非 `GET` 请求都是用户确认过的变更，同样需要管理员角色。管理端把它记入集群审计日志，动作为 `node.api`，detail 为
`admin_exec: 方法 路径: 状态码`，应答带版本时再附 `, config version N`，并带成员变更前后的版本与请求体的摘要，从不含请求体本身；
没有应答的请求记为 `unknown`，无法记录写入的请求会被拒绝。管理端上助手的级别受用户角色限制，只有集群范围的管理员才保留 `write`。

端点为 `GET /api/m/ai/proposals`（待处理的提案：用户自己的；级别为 `apply` 或 `write` 时为所有用户的）、
`GET /api/m/ai/proposals/{conversation}`（`?user=` 读取他人的：在运行中的配置上检查后的提案，含 `revision`、`etag`、`stale`、
`steps` 及各步骤的错误、`changed`、按格式的 `diff`、`valid`、`errors`、`unconverted`、`can_apply`）、
`POST /api/m/ai/proposals/{conversation}/apply`（`{"id", "revision", "etag", "media_tag", "user"}`；`200` 带 `outcome` 为 `applied` 或
`partial`、`version` 与清除结果；级别低于 `apply` 时 `403`；修订号不符或对话正在回答时 `409`；过期时 `412` 并重新提供提案；
检查未通过或 Admin API 拒绝时 `422`）、`POST /api/m/ai/proposals/{conversation}/discard`（`{"id", "user"}`）、
`POST /api/m/ai/writes/{id}/confirm`（`{"conversation", "revision", "etag"}`；`200` 带已应用的写入及其 `version`，`admin_exec`
请求则为管理 API 返回的 `status_code` 与该写入的 `result`；级别低于 `write` 时 `403`；写入已决定，或修订号、ETag 不是卡片所示时
`409`；配置已变时 `412`，写入过期、不保存任何内容；`admin_exec` 请求本身失败时 `422`，带其状态码与应答）、
`POST /api/m/ai/writes/{id}/cancel`（`{"conversation", "revision"}`；取消写入不改变任何内容）以及
`GET /api/m/ai/audit`（`?user=`、`?conversation=`、`?kind=` 为 `chat`、`apply`、`discard`、`write`、`exec` 或 `media`、`?before=` 某条记录的 `seq`、
`?limit=` 最多 500；最新的在前）。

### 页面上的草稿

级别为 `edit` 及以上的用户所要求的修改，会在其所在之处起草：在编辑配置的页面上（功能配置与通用配置中带表单及 `.conf`、`.yaml`、
`.json` 标签页的页面，以及各功能页面），助手把修改写入页面的表单或文本标签页，作为未保存的草稿；由人在页面上检查并点击
**保存并应用**，经页面通常的应用流程提交，记为此人的修改。助手从不点击它；级别为 `write` 的用户可以要求助手用
`page_save` 保存草稿，走同一条路径。

页面工具：`page_get`（级别 `read`）读取页面当前的内容（含未保存的修改）：其所编辑成员在草稿中的值（已脱敏）、当前标签页、
无法解析的文本以及上次保存的问题。`page_edit`（级别 `edit`）为页面所编辑的成员起草修改：整体设置成员（`members`，`null`
表示删除）、按 JSON 指针的操作（`ops`：`add`、`replace`、`remove`），或以页面某个标签页格式（`format` 为 `conf`、`yaml` 或
`json`）书写的本页部分（`text`），并附页面上显示的 `summary`。`page_revert`（级别 `edit`）撤回助手的草稿，回到首次起草之前
的内容；若人在此之后改过页面则被拒绝，此时由页面自己的 **撤回助手的草稿**（会先确认）或 **放弃修改** 完成。`page_save`
（级别 `write`）通过页面自己的“保存并应用”保存页面持有的草稿：页面列出变更并请用户确认（除非用户的 `confirm_writes` 关闭，此时直接
保存），并返回新的配置版本与警告，或页面错误。没有页面编辑配置、或页面没有未保存的改动时不做任何事；它会一直等待用户确认，是唯一
不受 30 秒限制的页面工具。

页面声明它所编辑的内容，面板将其作为 `editable`（`{"members", "formats", "tab", "unsaved", "assistant_draft"}`）随页面发送；
只有当前页面声明了编辑器时才提供页面工具，MCP 没有打开的页面，从不提供。草稿交给页面之前，fit 先在控制台线程池上检查：
它设置的每个成员都是页面所编辑的，都不在 `admin` 中，不写入任何密钥字段（模型看到的 `[redacted]` 值可以抄回，页面会放回
该处原有的值），文本按其格式可以解析，参数最多 256 KiB；未通过的草稿会被拒绝并说明原因，不会到达页面。页面无法容纳的修改
（其他成员、密钥、`admin`、角色自己的设置）改为提案；级别低于 `propose` 时，则加以描述，由人在编辑它的页面上完成。

页面随后像应用人工修改一样把草稿写入共享草稿，对文本运行它自己的检查（`POST /config/parse`，与手工输入的文本相同），标出
修改的字段，在表单上方显示带 **撤回助手的草稿** 的提示，在顶栏 **有未保存的修改** 旁显示 **助手草稿** 徽标，并以其修改的
内容应答。页面工具从不调用 `PUT` 或 `PATCH /config`、`/config/text`、reconcile、回滚或缓存清除，也不保存：在人保存之前，
配置版本、ETag 与 **配置历史** 列表保持不变，审计日志把页面工具的调用记为对话中的工具调用，从不记为一次修改。保存、放弃或重新读取
配置都会结束草稿的标记。

页面工具的调用以流中的 `page_call` 事件到达面板（`{"id", "name", "arguments"}`，参数为 fit 检查后的内容）；面板在当前页面上
执行，并以 `POST /api/m/ai/chat/page`（`{"conversation", "id", "result" | "error"}`；对话未在等待该调用时 `409`）应答，其结果
与其他工具的结果一样脱敏并受限。对话最多等待应答 30 秒，浏览器离开时即停止等待，但 `page_save` 会等待用户在页面审核中确认；
结束或停止对话会结束该等待，迟到的应答得到 `409`。

### 填写表单

在其他带表单的页面上，以及页面上打开的任何对话框中（模型、模板、告警规则、角色的设置），级别为 `edit` 及以上的用户
可以让助手用页面工具 `page_fill` 填写：像用户一样在字段中输入、勾选或取消复选框、选择下拉选项（页面自己的 input 与
change 处理照常运行），标出所填的每个字段，并说明填了什么。它从不提交、保存或点击按钮，也从不填写机密：密码框，以及
标签或名称表明是密码、secret、token 或 key 的字段，只列出不给值，并被拒绝。用户核对标出的字段后保存；保存像所有保存
一样先经过审核（见下）。`page_revert` 把字段恢复为填写之前的值。

面板把表单作为 `editable.fields` 随页面发送（`{"field", "type", "label", "value", "checked", "options", "secret",
"disabled"}`，至多 60 个，值截断到 120 个字符；`editable.form` 为 `dialog` 或 `page`）：有打开的对话框时为其中的表单，
否则当页面不编辑配置时为页面自身的表单（配置页面的表单用 `page_edit` 起草）。字段以页面给出的 id 命名（`data-ai-field`，
如 `f3`）。`page_fill` 接受 `{"summary", "fields": [{"field", "value"}]}`，值为字符串、数字或布尔值，至多 100 个字段、
每个值至多 64 KiB；在页面收到调用之前，fit 拒绝页面未列出的字段、机密字段以及其他类型的值，页面再次拒绝已不存在、
被禁用或为密码框的字段。`page_get` 附上整个表单（`form`：字段及完整的值与选项）。只有页面显示表单时才提供
`page_fill`，只有页面编辑配置时才提供 `page_edit`。打开对话框时，停靠的面板留在其旁，用户可就对话框与助手交流。

### 保存前审核

在工作台中编辑的内容，无论是否使用助手，每一次保存都先列出本次变更，用户确认之前不发送任何内容：配置页面的
**保存并应用**、导入配置、回滚到某个版本、助手的设置页，以及各角色与功能的表单和对话框的保存（模型、名称、设置、分组、
模板、告警规则、Webhook、角色、限制、订阅源、令牌、密码）。对话框 **保存前审核变更** 逐项列出：在哪个路径新增、删除或
修改了什么，修改前后的值（机密只显示“已修改”，从不显示值；按名称对应列表中的各项），文本则显示变化的行。**返回编辑**
保留未保存的修改；**确认并保存** 照常发送保存。助手起草或填写的变更会特别标出。

对话框中的 **让 AI 审核** 在其旁打开面板，使用技能 `change-review`，以各变更点作为页面的选中项（不含机密的值）：助手读取
所需信息，回答整体概要、各项变更、风险、看起来有误或遗漏之处，以及是否可以保存；它从不保存。提案的应用有其自己的确认
（含完整差异，见[提案](#提案级别与审计日志)）。不属于保存编辑的操作（删除、暂停、运行、测试、踢出、清除）保留各自的确认。

工作台页面为此使用 `core/ui.js` 的 `UI.review(o)`（返回是否保存的 Promise）、`UI.reviewed(o, save)` 与
`UI.changes(before, after)`。

### 技能

技能是一个命名的任务：何时使用、说明做法的提示词、可调用的工具、所需的输入，以及（如需要）它自己的模型。它以 Markdown 书写：
两行 `---` 之间为 YAML front matter，其后为提示词：

```markdown
---
name: ops-check
title: Ops check
title_zh: 运维检查
description: Checks what the ops team checks every morning.
description_zh: 检查运维团队每天早上检查的内容。
tools: [status_get, upstream_health, config_propose]
inputs:
  - name: upstream
    description: The pool to look at.
    required: false
model: anthropic/claude-sonnet-5-5
examples:
  - Is everything up this morning?
---
Read the status and each upstream's health, and say what is down and why.
```

`name`（小写字母、数字与 `-`，最多 40 个字符）、`title` 与 `description` 为必填；`title_zh` 与 `description_zh` 是工作台
中文界面显示的内容；`tools` 列出可调用的工具，还会再按用户级别与设置收窄（`ask_user` 始终可用）；`model` 为设置中某个提供方
的 `provider/model`，或默认提供方的某个模型；`inputs`（最多 8 个）与 `examples`（最多 8 个）显示在技能页与面板中。一个技能
最多 32 KiB。不符合上述格式的 front matter（未列出的键、类型不对的值、已被占用的名称、无法解析的 YAML）会被拒绝，并给出出错
的行号。

fit 内置 33 个技能，嵌入在二进制中：`explain`、`route-builder`、`reverse-proxy`、`tls-acme`、`rate-limit-auth`、
`cache-tuning`、`diagnose`、`drift-explain`、`log-analysis`、`security-review`、`migrate`、`media-setup`、
`llm-mesh-setup`、`tunnel-setup`，媒体库的 `vod-setup`、`channel-scheduler`、`library-health` 与
`playback-troubleshoot`（见[下文](#媒体库)），集群的 `fleet-health`、`rollout-planner` 与 `cluster-drift`
（见[下文](#跨集群)），数据同步的 `sync-pipeline`（见[下文](#数据同步)），BitTorrent 的 `bittorrent-setup` 与
`torrent-troubleshoot`（见[下文](#bittorrent)），WebDAV 的 `webdav-setup`（见[下文](#webdav)）、`l4-proxy`、
`forward-proxy`、`access-lists`、`service-discovery`、`admin-api-access`、`change-review`（保存前的审核对话框中的 **让 AI 审核** 运行它）、
`save-config`——把要求的配置变更做好、检查并保存为一个新版本，报告版本与警告，并修正检查不过的地方——以及 `admin-ops`
——执行没有工具覆盖的管理 API 运维请求（重新加载、回滚、一致性修复、缓存清除、日志切割或清理，以及媒体、种子或同步运维），
先读取，再报告状态码、版本与 warnings。**技能** 页把它们与用户添加的技能一起列出：每个技能的标题与用途、所列的工具（本用户不可
调用的以删除线显示）以及是否启用；可查看全文、导出为 `.md`，并用 **试用** 以其示例运行。级别为 `apply` 或 `write` 的用户可以添加技能
（从模板或导入 `.md` 文件）、编辑与删除已添加的技能，并启用或停用任意技能；内置技能不能修改或删除，但可以导出、改名后作为自己的
技能添加，再停用内置的那个。添加的技能由所有控制台用户共享，最多 64 个，与停用了哪些内置技能一起保存在 store 的
`assistant.skills` 段中；没有 store 时只保留到 fit 重启。

在面板中，**技能** 按钮用于选择技能，在消息开头输入 `/` 会列出匹配的已启用技能；`/name 其余内容` 以其余内容运行该技能。输入框
上方的标签显示对话运行的技能，点 × 停止使用。没有技能时，每次调用的系统提示会列出已启用的技能（每个只有名称与一句英文描述），
当用户的请求符合某个技能时，模型用 `skill_load` 加载它：该工具的结果是技能的完整提示词，此后对话运行该技能。技能运行期间，
系统提示带上它的提示词而不带目录，提供给模型的工具是技能所列、且用户级别与设置允许的那些，外加 `ask_user`；技能所列但超出
级别的工具不会提供，提示中会说明。目录最多占模型窗口的十分之一：超出时只列名称。审计日志记录每次回答运行的技能。

端点为 `GET /api/m/ai/skills`（所有技能，不含提示词，各带 `builtin`、`enabled` 与 `tool_state`，以及本用户能否修改）、
`POST /api/m/ai/skills`（`{"source"}`：添加；`400` 带 `{"error", "line"}`，名称已被占用或超过 64 个时 `409`）、
`GET /api/m/ai/skills/{name}`（全文，含 `prompt` 与 `source`）、`PUT`（替换已添加的技能，名称可变）、`DELETE`，以及
`POST /api/m/ai/skills/{name}/enable` 与 `.../disable`；修改需要 `apply` 或 `write` 级别（低于 `apply` 时 `403`）。`POST /api/m/ai/chat`
可随消息带 `"skill"`（技能名，或 `""` 停止对话的技能）与 `"inputs"`（技能的输入，每个最多 2 KiB，作为数据发给模型）；以某个
已启用技能的 `/name ...` 开头的消息等同于 `"skill": "name"`。其 `start` 事件带上对话运行的 `skill`，`skill` 事件表示
`skill_load` 设定了技能。

### 页面上的“问 AI”

在工作所在之处，页面上有 **问 AI** 按钮。点击后面板以新对话打开：选好技能、填好其输入，把所问的对象作为页面的选中项（与
`WB.select` 一样随页面作为上下文发送），并以用户的语言写好问题、立即发送：第一个回答即针对该对象。问题作为用户的消息显示在
对话中，与手动输入的一样。

| 位置 | 技能 | 输入 | 作为选中项发送的内容 |
| --- | --- | --- | --- |
| 保存的问题、保存失败、文本无法解析的 `.conf`/`.yaml`/`.json` 标签页 | `explain` | `error`：错误及每个问题（带路径、行与列）；`path`：问题只涉及一个成员时为该成员 | 各问题；它们所针对的文本：每个问题所在行附近的行（带行号），表单保存时则为草稿在各问题路径上的值 |
| 表单的每个字段（名称旁的按钮） | `explain` | `path`：其 schema 路径（`routes.handler`，不含下标与键） | 字段在草稿中的路径（`routes[0].handler`）、类型与值 |
| **一致性检查** 页面的每处差异 | `drift-explain` | `difference`：其 ID | 名称、种类、类别、详情与可用的修复（不含其值：技能会自行读取） |
| **监听** 菜单的每个端口，以及端口下每个列出路由的条目 | `diagnose` | `route`：端口或条目所含路由的名称 | 端口（名称、地址、实际绑定的地址、协议、标记）、其条目，以及各路由的匹配、处理器、上游与中间件 |
| **反向代理 → 路由** 中的每条路由 | `diagnose` | `route`：其名称 | 其匹配、处理器、上游、监听与中间件 |
| **概览** 与 **反向代理 → 上游** 中有后端不可用的上游 | `diagnose` | `route`：代理到它的路由 | 其各后端：地址、是否可用、是否被健康检查判为不可用、在途、成功、失败 |
| **概览** 中的突增：两次刷新之间增加的错误计数（上游的失败请求、被拒绝的连接、失败的重载），保留列出一分钟 | `diagnose` | `route`（上游的突增） | 该计数、增加了多少、用了几秒、累计值，以及该上游的各后端 |
| **媒体库**条目页上的探测错误 | `library-health` | `library`、`item` | 媒体库、条目、文件及其错误 |
| **频道**页上出错的推流目标 | `channel-scheduler` | `channel`：目标属于频道时为该频道 | 该目标：名称、流、频道、协议、服务器（从不含推流密钥）、状态、错误、连接与失败次数 |
| **播放 URL** 与**指标**页上被拒绝（403）的策略 URL | `playback-troubleshoot` | `policy`、`status`：`403` | 该策略及其按原因统计的拒绝 |
| 管理端的**集群 → 概览**：集群（所示成员）与每张成员卡片 | `fleet-health` | `group`（所筛选的分组）；或 `member` | 成员状态摘要：状态、错误、版本、漂移、最近到期的证书、不可用后端 |
| 发布页上失败的批次 | `rollout-planner` | `rollout`、`batch`，及其 `group` 或 `template` | 发布的类型、状态、原因与策略，以及该批成员的健康检查与错误 |
| **集群 → 漂移与告警**上漂移的成员 | `cluster-drift` | `member` | 其与模板的同步及一致性检查的计数 |
| LLM 角色的链路图，隧道的全景图与链路 | `diagnose` | — | 选中的方框或连线，以及所绘制的图：方框及其信息，连线的延迟、调用、错误与速率（隧道图会先关闭，以便看到面板） |
| **隧道角色 → hub → 监听**中失败的监听，或节点、proxy 的 **hub** 页上出错的上联 | `tunnel-setup` | — | 该监听（协议、地址、路径、错误）或该上联（名称、状态、错误） |
| **WebDAV** 页上某个共享的计数 | `webdav-setup` | — | 该共享：其根目录、锁的存放方式、已持有的锁与上限、按方法的请求数、字节数、失败的上传与 503 |
| **WebDAV** 页上的一把锁 | `webdav-setup` | `path`：它所锁定的路径 | 该锁：根目录、路径、深度、类型、用户与持有者，以及到期时间 |
| **BitTorrent → 种子** 中种子的行与其页面 | `torrent-troubleshoot` | `torrent`：其名称或 ID | 其状态、被角色保持的原因、错误、进度、速率、对端与分类 |
| **BitTorrent → Tracker** 页上的拒绝 | `torrent-troubleshoot` | — | 按原因统计的拒绝、跟踪的种子与对端、是否私有及其白名单 |
| **BitTorrent → RSS** 上订阅源的错误 | `torrent-troubleshoot` | `error`：所显示的错误 | 该订阅源的结果、错误、间隔，以及已见过与已添加的条目 |
| 面板或**提案**页的卡片上，应用失败或检查未通过的提案 | `explain` | `error`：失败原因，或各问题及其路径 | 提案：其步骤、改动的成员、修订号与基础版本、是否过期，以及错误 |
| **审计日志**页上失败、被拒绝或过期的记录 | `explain` | `error`：该记录的结果与详情 | 该记录：类型、用户、对话、结果、详情、工具与成员，以及版本 |

只有面板出现的地方才有这些按钮：控制台提供 `ai` 模块，且用户级别不是 `off`。没有该模块时不创建按钮，级别为 `off` 的用户
也没有；面板读到用户级别之前按钮保持隐藏。已停用的技能不使用——问题照常发送，对话中会说明；回答进行中点击会被拒绝并提示。密钥不外泄：路径含密钥的字段
不带其值，文本中设置密钥的行以 `[redacted]` 代替，选中项先在页面上限定大小（字符串截断为 1,500 字符，列表截断为 40 项，整体
8 KiB），再像所有页面上下文一样由服务端脱敏并截断为 16 KiB。每个输入至多 2 KiB。

### 媒体库

媒体库的工具（I152）经进程内的 Admin API 读取[媒体库](media-library.zh-CN.md)中的各媒体库、`vod` 路由、频道与 `media_auth`
策略，与 **媒体库** 页面一样；它们与其他工具一样按级别提供：

| 工具 | 级别 | 作用 |
| --- | --- | --- |
| `media_library_search` | `read` | 各媒体库及其扫描、错误与文件池；或某个库的目录问题与一页条目（默认 25，最多 100），可搜索（`q`）与过滤（`codec`、`errors`、`min_height`、`max_height`） |
| `media_item_get` | `read` | 条目全貌（文件、轨道、编码、码率版本、音频、字幕、海报、sidecar、探测错误）、当前使用情况（`GET /media/library/{name}/usage`），以及（带 `sidecar` 时）其 sidecar 或依文件名生成的草稿 |
| `channels_status` | `read` | 各频道的状态、错误、正在与即将播放的条目及进度、计数与推流目标（状态、字节、码率、最近错误；目标 URL 只含协议、主机与 app），以及 streaming 自身的推流目标 |
| `playback_sessions` | `read` | 各策略的 `url_signing` 设置、按名称列出的密钥（及哪些可轮换）、正在播放的会话与按原因统计的被拒 URL、播放最多的资源、`vod` 缓存与各库的文件池；指定策略时（未指定时为唯一签发 URL 的策略）按主体与开始时间分页列出会话（默认 50，最多 200），可按 `resource` 或 `subject` 缩小，并给出各主体正在播放的会话数与 `max_sessions` 的对比 |
| `media_scan_propose` | `propose` | 重新扫描某个媒体库 |
| `media_session_end_propose` | `propose` | 结束某策略的播放会话，每个按所显示的主体与其 ID 指定（最多 100 个） |
| `media_key_rotate_propose` | `propose` | 轮换策略的密钥（按名称指定密钥环中的一个、全部，或单一密钥）：仅限保存在 `secret_file` 中的密钥 |
| `media_file_propose` | `propose` | 重命名、移动或删除条目的文件，或写入其 sidecar，每个条目一步 |

**交给模型的内容。** 任何工具都不会把密钥、签名或播放 URL 交给模型：Admin API 的媒体接口本身不返回这些；配置中推流目标的
`url` 整体脱敏（其中含推流密钥）；无论出现在何处（错误、日志行、页面上下文），查询串带 `sig=` 的 URL 或路径都会被替换为
`[redacted playback URL]`，单独出现的 `sig=` 或 `fit_media_grant=` 的值替换为 `[redacted]`。测试 URL 只由 **播放 URL** 页签发，
任何工具都不会签发。会话的主体以 `subject-` 加上其 HMAC 的 16 位十六进制发送，HMAC 的密钥由 fit 每次启动时生成，fit 运行期间
同一主体的哈希不变；除非设置了 `admin.assistant.data.send_subjects`（设置页的 **原样发送播放会话的主体**）。提案工具接受两种形式的
主体。地址与会话 ID 原样发送。

**媒体步骤。** 提案工具与配置的提案工具一样，向对话唯一的待处理提案加入步骤。它们是操作而不是配置：与任何一种配置变更同在
一个提案中（与缓存清除一样），在配置之后按提出的顺序执行，然后才是缓存清除；每一步都以应用提案的人的身份（`Fit-Console-User`）
经 Admin API 的媒体接口执行，因此文件的修改以该用户的 `media` 条目写入审计日志，与应用本身的条目并列。每一步都在当前运行状态上
检查：媒体库、条目、策略、密钥与会话存在，只轮换保存在文件中的密钥，sidecar 必须是媒体库能读取的，每个条目只有一个文件步骤，
已不再播放的会话会被略去并注明。文件步骤会读取条目的使用情况（`GET /media/library/{name}/usage`）：播放列表或节目表包含它的
频道、正在或即将播放它的频道，以及正在播放它的观众；步骤的结果会告诉模型，提案卡片与确认对话框也会显示，并说明此修改对它们的
影响（删除某个频道正在播放的文件会写出该频道的名称）。提案视图带有 `media`（每一步及其使用情况、警告、会话与 sidecar 的差异）与
`media_tag`（所示各条目使用情况的摘要：是否在用、引用或播放它的频道、是否有观众在播放）；应用时回传它，若与当前使用情况不符则返回 `412`，并以新的警告重新提供提案。随后，对用户确认过
的正在使用的条目带 `force` 发送；期间才开始被使用的条目会被媒体库拒绝，记为该步骤的错误。某一步失败时其余步骤仍会完成，结果为
`partial`，并给出每一步的结果（应答中的 `media`）。

**MCP。** 媒体工具与其他工具一样在 `/mcp` 上提供：读取类工具提供给级别为 `read` 的令牌，提案工具提供给级别为 `propose` 的令牌；
其提案只能在 workbench 中应用。

**技能。** `vod-setup` 根据网站描述配置媒体库、其 `vod` 路由与 `url_signing`；`channel-scheduler` 用文字描述的条目生成频道的
播放列表或节目表及其推流目标，并排查推流目标失败的原因；`library-health` 找出探测错误、缺失的码率版本或字幕以及播放器无法播放的
编码，并给出用 ffmpeg 处理文件的步骤；`playback-troubleshoot` 根据按原因统计的 403、会话上限、授权、缓存与文件池找出观众被拒或
卡顿的原因，并可提议结束会话。媒体页面上的 **问 AI** 按钮会运行它们（见上表）。

### 数据同步

**数据同步** 菜单（I190）包含 sync 角色的管道：**管道** 页列出各管道的状态、来自页面轮询的吞吐与延迟迷你走势图、已读取与已确认的
记录、错误数与最近的错误、队列与保留的死信（以及草稿中尚未运行的管道），并可 **新建管道**；单个管道的 **概览**（暂停、恢复、
重新快照、测试连接与试运行，计数、sink 与作业）、**编辑**（共享草稿中由 schema 生成的表单，保存并应用前可对草稿测试连接与
试运行）、**检查点**（设置或重置）与 **死信**（重放或丢弃）；**同步配置** 编辑整个 `sync` 成员。每个会跳过、重写或丢失记录的
修改都会先询问。

助手用四个只读工具读取它们，这些工具不修改任何管道：暂停、恢复、快照、检查点与死信都由人在页面上操作。

| 工具 | 级别 | 作用 |
| --- | --- | --- |
| `sync_pipelines` | `read` | 各管道的状态、最近的错误、计数、吞吐、延迟与保留的死信；或单个管道的完整状态及运行中的配置 |
| `sync_test` | `read` | 测试运行中管道的源与 sink 连接，不写入任何记录 |
| `sync_dry_run` | `read` | 运行中管道的前几条记录（5 条，至多 20 条）经过各转换，从检查点或起点开始，不写入任何内容 |
| `sync_dead_letters` | `read` | 管道的死信（20 条，至多 100 条，可从某个 ID 之后）：错误、失败位置、尝试次数与记录 |

试运行与死信中的记录是用户的数据：其 key 与行中的每个值交给模型时只显示其类型（`(string)`、`(int)`，map 按字段名），除非设置了
`admin.assistant.data.send_records`（设置页的 **原样发送同步试运行与死信中的记录**）；命名空间、操作、位置与错误始终发送。在
管理端上，`sync_pipelines` 与 `sync_dead_letters` 接受 `member`。技能 `sync-pipeline` 根据一句话描述生成管道，并找出管道停滞、
延迟、停止或积压死信的原因；管道最近的错误与死信旁的 **问 AI** 按钮会运行它。

### BitTorrent

[BitTorrent 页面](bittorrent.zh-CN.md#页面)（I204）配有四个只读工具和三个提议工具：它们经 Admin API 读取
`bittorrent.client` 与 `bittorrent.tracker` 角色，并像媒体工具一样向对话的提案加入步骤：

| 工具 | 级别 | 作用 |
| --- | --- | --- |
| `bt_torrents` | `read` | 种子的简要信息（状态、保持原因、错误、进度、大小、速率、peer、分享率、剩余时间），可按状态、分类与名称筛选（50 个，最多 200 个），并附备用速率 |
| `bt_torrent` | `read` | 种子的状态、前 100 个文件及其优先级、前 50 个 peer，以及其 tracker 与 Web 种子 |
| `bt_tracker_stats` | `read` | tracker 的总计与按原因统计的拒绝，以及前 50 个种子的 swarm（白名单中的，或公开 tracker 按 info hash 排序的） |
| `bt_rss` | `read` | RSS 自动下载的订阅源（上次轮询、结果、计数）与规则，以及最近见过的条目；订阅源 URL 只给出 scheme、主机和最后一段路径 |
| `bt_add_propose` | `propose` | 按磁力链接或 .torrent URL 添加种子，可指定分类、暂停或顺序下载 |
| `bt_pause_propose` | `propose` | 按 ID 暂停种子（最多 100 个） |
| `bt_resume_propose` | `propose` | 按 ID 恢复种子（最多 100 个） |

**交给模型的内容。** 不含 passkey：种子的磁力链接被省略，tracker 的 URL 只保留协议、主机与路径最后一段
（`https://tracker.example/[redacted]/announce`），Web 种子的 URL 去掉用户与查询，peer 去掉 ID，也没有工具读取用户的
passkey（由 Tracker 页面为人读取）。**BitTorrent 步骤**与提案的媒体步骤放在一起（视图与应用应答中的 `media`）：按当前运行
状态检查（角色及其客户端在运行；磁力链接指明其种子且客户端尚未持有，或仅以 `bt_stream` 即时添加的方式持有，此时会转为普通
种子保留；URL 为 http 或 https；分类属于客户端；所列种子存在，已暂停或未暂停的会附说明后略去），然后在任何配置修改之后、
按顺序经 `/bittorrent/torrents` 以应用提案的人的身份执行。期间被移除的种子会使提案不再通过检查；在检查与该步骤之间被移除的
计为已不存在。在管理端上，只读工具接受 `member`。

### WebDAV

[WebDAV](webdav.zh-CN.md) 处理器的共享（I237–I242）由两个只读工具读取，锁则通过提案移除，与媒体、BitTorrent 的步骤相同：

| 工具 | 级别 | 作用 |
| --- | --- | --- |
| `webdav_shares` | `read` | 当前提供的目录：各自的根目录、锁的存放方式（`memory`，或配置 `shared_locks` 时的 `redis`）、已持有的锁与其上限、服务它的路由、按方法的请求数、上传与下载字节数、成功与失败的上传，以及磁盘繁忙被拒的请求 |
| `webdav_locks` | `read` | 已持有的锁：根目录、路径、id、深度、类型、持有该锁的用户、持有者与到期时间；可按共享筛选并分页 |
| `webdav_unlock_propose` | `propose` | 按 id 移除崩溃客户端遗留的锁 |

共享的设置、用户与只读名单属于配置：`config_get` 的 `routes` 列出处理器为 `webdav` 的路由及其中间件。**到达模型的内容**：
锁的令牌以锁的 `id` 出现，移除时按它指定；口令哈希不会到达模型，配置的脱敏会处理它们。该步骤与媒体、BitTorrent 的步骤同在
一个提案中，在配置变更之后按顺序经 `DELETE /webdav/locks/{token}` 以应用者的身份执行；在此期间已消失的锁计为已不存在。
技能 `webdav-setup` 配置共享，并找出客户端被拒或文件被锁的原因；WebDAV 页面上的共享与锁带有运行它的 **问 AI** 按钮。

### 跨集群

在管理其他 fit 的管理端（`admin.cluster`）上，助手还会读取集群并提议跨成员的修改（I153）：工具 `cluster_members`、`cluster_templates`、
`cluster_rollouts`、`cluster_metrics`、`cluster_certs`、`cluster_log_tail` 与 `cluster_bittorrent`（成员的
BitTorrent 角色与分发），读取 Admin API 的读取工具上的 `member` 参数，以及 `rollout_propose`、
`cluster_op_propose` 与 `drift_fix_propose`：它们生成发布规划或经检查的操作，由人在集群页面上以其自身的确认启动，从不是对话提案的步骤。
在写级别上，`admin_exec` 也接受 `member`，经管理端把请求发到该成员的 Admin API，并受集群指南所述的角色、只读与 schema 门限制。
用户在管理端上的角色与助手的级别都会检查，取更窄的；成员的凭据不会到达模型。技能 `fleet-health`、`rollout-planner` 与 `cluster-drift`
只在管理端上提供。见[管理端上的助手](cluster.zh-CN.md#管理端上的助手)。

### 迁移与安全审查

内置技能中有两个完成整件任务，fit 在固定的配置集上检验它们。

**`migrate`** 把 nginx、Caddy 或 Traefik 的配置迁移到 fit：把配置粘贴在 `/migrate` 之后，来源不明显时给出输入 `from`
（`nginx`、`caddyfile` 或 `traefik`）。nginx 与 Caddyfile 的文本先经过 `adapt_convert`，即 `fit adapt` 的转换器；它的
警告各带源行号，是留给模型的部分：模型手工转换（nginx 的 `allow` 与 `deny` 写成 `remote_ip` 匹配，旁边加一条回答 403 的
路由；`expires` 写成 `Cache-Control` 头），或列为未转换。Traefik 的 YAML（entry point、router、service、middleware）与
Docker 标签没有转换器，由模型按[从 Traefik 迁移](migrating-from-traefik.zh-CN.md)中的对应自行转换。结果合并进运行中的配置：
保留 fit 已有的 listener、路由与上游，在 fit 已监听的地址上复用那个 listener，重名的改名，不写 `admin` 也不写任何密钥，
因此配置无法带上的密码所保护的路由会回答 401，直到有人在页面上添加它们。结果用 `config_validate` 检查后成为一个提案，其
`unconverted` 列出每个未迁移的项，带源行号、原因以及 fit 中最接近的做法。面板与提案页把这份清单与差异一起显示；提案的应用与
其他提案相同。

**`security-review`** 读取配置、状态与证书，每行写一条发现，形如 ``- **high** `routes[2]` (admin-panel): what is wrong. Fix: the change.``，
最严重的在前，最后一行列出检查过且没有问题的内容。它至少检查：控制台可从任何地方访问、与 HTTPS 并存却不重定向的明文 HTTP、
即将到期的证书、要求客户端证书却不强制、任何人都能访问的指向内网或元数据地址的路由、没有认证的管理或内部路由、没有限制的
上传与登录、信任所有地址的 `trusted_proxies`、目录列表与点文件、过长的超时，以及写在配置里的密钥。用户要求时，它为能修复的
每条发现提出一个步骤；对 `admin` 或密钥的修改则说明如何在文件中修改。

**评估。** `assistant/testdata/eval` 中有两组配置：五个待迁移的配置（两个 nginx、一个 Caddyfile、一个 Traefik YAML 与一组
Docker 标签），每个都带一组请求及其提案应用到一个小型运行配置后这些请求应到达的地方，以及必须列为未转换的项；还有两个埋了问题
的 fit 配置，每个都带审查必须给出的发现（按成员）。`make assistant-eval` 用某个模型运行它们：

```bash
FIT_EVAL_KIND=anthropic FIT_EVAL_MODEL=claude-sonnet-5-5 FIT_EVAL_API_KEY=... make assistant-eval
```

它逐个报告：提案是否通过检查（与 `fit validate` 相同：加载并编译）、是否已应用并保留了路由、列出了多少未转换的项、审查找到了
多少埋下的问题，以及各自的工具调用与 token 数；最后给出每组通过的数量。`FIT_EVAL_BASE_URL`、`FIT_EVAL_API_VERSION` 与
`FIT_EVAL_CONTEXT` 像 `admin.assistant` 那样设定提供方，`FIT_EVAL_CASES` 用正则表达式挑选用例，`FIT_EVAL_REPORT` 把报告写成
JSON，`FIT_EVAL_RECORD=1` 把模型的回答写回各用例的 `recorded.json`。配置中提到、而本机没有的文件（证书、静态根目录）代表来源
机器上的那些文件。CI 不调用任何模型：`go test ./assistant` 用记录的回答运行同样的用例，每个都必须通过。

### MCP 服务器

`admin.assistant.mcp`（不设置时关闭）在控制台地址的 `/mcp` 上以 [Model Context Protocol](https://modelcontextprotocol.io)
提供助手，让外部代理（Claude Code、Cursor、MCP SDK 的客户端）使用面板所用的能力：

| MCP | fit 提供的内容 |
| --- | --- |
| tools | 当前设置下令牌级别允许的注册表工具及其 schema，结果像发给模型时一样脱敏并截断；不提供 `ask_user` 与页面工具，它们需要用户本人与打开的页面 |
| prompts | 已启用的技能，技能的输入即其参数；提示词为技能的提示词及其使用的工具 |
| resources | `fit://config/base`、`fit://config/effective`、`fit://status`、`fit://versions`、`fit://schema`、`fit://docs/reference` 及其各章；模板 `fit://schema/{path}`、`fit://versions/{n}` 与 `fit://docs/reference/{chapter}`；像发给模型时一样脱敏，每个最多 1 MiB |

```json
{
  "admin": {
    "console": {"users": [{"username": "ada", "password_hash": "$2a$10$..."}]},
    "assistant": {
      "users": [{"username": "ada", "level": "apply"}],
      "mcp": {"allow": ["127.0.0.1", "::1"], "max_calls_per_minute": 120}
    }
  }
}
```

代理以 **MCP 令牌** 认证，令牌在工作台的 **助手 → MCP** 页上创建：名称、级别（`read`，或级别为 `propose`、`apply`、`write` 的用户可选
`propose`）、天数（最多 `max_token_days`，默认 90），以及可选的使用来源地址。令牌只显示一次：fit 只保存其密钥的 SHA-256，存于
store 的 `assistant.mcp` 段中，没有 store 时只保存在内存中直到 fit 重启；令牌在同一页上吊销。令牌的调用具有其级别，并受每次请求时
所用设置中其用户级别的限制，因此用户被降为 `read` 或 `off` 时其令牌随之降级；令牌的用户不再是控制台用户时被拒绝。用户看到自己的
令牌；级别为 `apply` 或 `write` 的用户可查看并吊销所有人的令牌。

级别为 `propose` 的令牌可使用提案工具：每次调用向该令牌唯一的待定提案加入一步，提案保存在其用户名为 `MCP: <令牌名>` 的对话中，
并返回提案 ID 与 **提案** 页的链接。没有应用工具：提案只在那里应用，由级别为 `apply` 或 `write` 的用户点击应用并在对话框中再次确认，与所有
提案相同。同一令牌的提案调用依次执行，使提案一次只加入一步。

传输方式为 Streamable HTTP，支持协议的两个时代：修订版 `2026-07-28` 为无状态，每个请求在 `_meta` 中带协议版本，并带
`Mcp-Protocol-Version`、`Mcp-Method` 与 `Mcp-Name` 请求头，fit 会将其与请求体核对（`server/discover` 返回 fit 提供的内容）；
`2025-11-25`、`2025-06-18` 与 `2025-03-26` 以 `initialize` 打开会话（`Mcp-Session-Id`，以 `DELETE` 结束）。每个请求是一条
JSON-RPC 消息的 `POST`；客户端接受 SSE 时 `tools/call` 以 SSE 流应答（工具运行期间发送 ping，然后是结果），其余以 JSON 应答；
客户端切断流即取消调用；`GET` 返回 `405`，因为 fit 不主动发送任何内容。

每个请求依次检查：调用方地址是否在 `allow` 中（不设置时仅限回环地址；`403`）、`Authorization: Bearer` 中的令牌（缺失、错误、
已吊销或已过期时 `401`）、令牌自身的来源地址（`403`）、用户级别（`off` 时 `403`），以及令牌的上限：`max_calls_per_minute`
（120）与 `max_concurrent_calls`（4）超出时回答 `429` 并带 `Retry-After`，`max_request_bytes`（1 MiB）超出时 `413`，
`max_sessions`（4）超出时结束最久未用的会话，`session_idle_timeout`（1h）结束空闲会话。工具调用在控制台的线程池上运行，
最长 30 秒；不读取其流的客户端在队列超过水位一分钟后被切断。每次工具调用、资源读取与提示词获取都记入审计日志，来源为 `mcp`
并带令牌名称。与所有请求一样，控制台的 `Origin` 检查会拒绝其他网站的浏览器。

把 fit 加入 Claude Code（用你的令牌替换 `<token>`）：

```sh
claude mcp add --transport http fit http://127.0.0.1:2020/mcp --header "Authorization: Bearer <token>"
```

以 JSON 配置的客户端（Cursor、项目的 `.mcp.json`）使用
`{"mcpServers": {"fit": {"type": "http", "url": "http://127.0.0.1:2020/mcp", "headers": {"Authorization": "Bearer <token>"}}}}`。
MCP 页以控制台自己的地址显示这两者。fit 的助手不调用任何外部 MCP 服务器。

该页的端点为 `GET /api/m/ai/mcp`（服务器是否开启、带默认值的设置、端点与令牌，从不含哈希）、`POST /api/m/ai/mcp/tokens`
（`{"name", "level", "days", "allow"}`：返回 `{"token", "view"}`，令牌只显示这一次；名称已被占用或超过
`max_tokens_per_user` 时 `409`）与 `DELETE /api/m/ai/mcp/tokens/{id}`。设置经 `PUT /api/m/ai/settings` 与助手设置一起保存。

## 管理其他 fit

设置了 `admin.cluster` 的 fit 是其他 fit（成员）的**管理端**：它把成员的地址和管理员凭据保存在 store 中，读取每个成员的状态，
并在工作台的**集群**菜单（概览、节点与各成员的页面）中显示，以控制台模块 `cluster` 提供。以 `fit run -admin` 运行只含
`admin.cluster` 的配置即可得到一个管理端。[集群管理](cluster.zh-CN.md)介绍这些页面、如何访问与信任成员、各类问题、模块的 API，
以及如何访问 NAT 后面的成员；设计见[决定 033](decisions/033-cluster-management.zh-CN.md)。

## 角色的页面

[llm](llm.zh-CN.md) 和 [tunnel](tunnel.zh-CN.md) 的角色也可以有自己的页面，各由角色的 `console` 设置：字段与
`admin.console` 相同，但 `address` 必填，并运行在监听器的 fib 引擎上，供没有 `admin.console` 的机器上的角色使用。每个都提供
同样的 workbench，菜单中只有该角色的模块。它们的用户、登录、锁定、会话、`access` 和 TLS 规则与控制台的相同，只是各有各的表。角色页面
所做的修改（无论在角色自己的控制台上，还是作为 `admin.console` 的 workbench 中的模块）写回配置中该角色的成员，与控制台的修改
经同一路径应用，所以会出现在“配置历史”页面中，有 store 时也封存进 store。配置本身的页面把这些成员作为整体编辑：角色的页面用来
操作角色，配置的页面用来管理配置。

## workbench 的模块

页面是 `app/workbench/web` 中的纯 HTML、CSS 和 JavaScript，嵌入二进制、从内存提供，不从别处获取任何东西。`core/` 中是各模块
共用的库（`ui.js`、`ui.css`）与 workbench 本身（`workbench.js`）；每个模块是一个脚本，用 `WB.module` 注册自己，写明它调用
哪个服务端模块的 API、在菜单中的位置以及它的页面。提供页面的控制台提供某模块的服务端模块时，该模块才显示。模块还可以在每个页面的
顶栏放一个工具（`topbar`，如助手的按钮）；页面可以用 `WB.select` 声明其选中项，`WB.page` 会把它与当前页面一起交给助手面板。
页面用 `FitAI.askButton(spec)`（`ai/ask.js`）创建“问 AI”按钮，`spec`（或点击时返回它的函数）为
`{skill, message, inputs, selection}`；用户的助手关闭时返回 `null`，所以页面先检查 `window.FitAI`，再放置得到的按钮。动态
`nav` 的菜单节点或条目可带 `ask`（同样的 spec），其行上即有按钮。
