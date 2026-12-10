# Admin API 与加密隧道

[English](admin-api.md) | [简体中文](admin-api.zh-CN.md)

fit 的 Admin API 读取和替换运行中的配置；作为管理端时，它还在那里提供集群的端点。它默认监听回环地址。**加密隧道**让其他
主机上的程序经 TLS 访问它，而 API 本身留在回环地址。两个监听都在工作台的 **API 令牌** 页面配置，并在 **监听** 与
**概览** 页面列出。设计见[决定 041](decisions/041-admin-api-tunnel.zh-CN.md)。

- [API 自己的监听](#api-自己的监听)
- [令牌](#令牌)
- [加密隧道](#加密隧道)
- [证书](#证书)
- [检查证书文件](#检查证书文件)
- [使用](#使用)
- [工作台的页面](#工作台的页面)
- [排查](#排查)

## API 自己的监听

`admin.address` 是 API 监听的位置，未设置时为 `127.0.0.1:2019`；也可以是 Unix 套接字（`unix/<路径>`）。它在 fit 启动时
读取，修改需要重启。非回环地址需要 `token_file` 与 TLS（`cert_file` 和 `key_file`），使令牌不会以明文传输；回环地址的
API 在存在令牌之前不要求令牌。API 以 HTTP/1.1 提供，连接上限为 `admin.max_conns`，带超时与有界的头部。

隧道向这个地址转发。隧道启用时，该地址必须是回环地址或 Unix 套接字：隧道与 API 之间的链路留在本机，由隧道保护外部访问。

## 令牌

每个请求携带 `Authorization: Bearer <令牌>`。令牌是 `admin.token_file` 的，或在工作台 **API 令牌** 页面签发的：有名称、
可过期、可吊销，按其 SHA-256 保存在 store 中。只要 API 有任一种令牌，每个请求都必须携带一个；没有时，回环地址上的 API
允许本机客户端不带令牌。隧道接受同样的令牌并在转发前校验，因此启用隧道绝不会暴露没有令牌的 API。见
[API 令牌](console.zh-CN.md#api-令牌)。

## 加密隧道

`admin.tunnel` 是 Admin API 自己启动的 TLS 监听：

```json
{
  "admin": {
    "address": "127.0.0.1:2019",
    "tunnel": {"enabled": true, "address": ":8443", "cert": "admin"}
  }
}
```

| 字段 | 默认 | |
| --- | --- | --- |
| `enabled` | `false` | 是否提供隧道。 |
| `address` | | 监听位置，如 `":8443"`；启用时必需。 |
| `cert` | `"admin"` | 证书来源：`admin`（API 的 `cert_file` 与 `key_file`）、`own`（隧道自己的）或 `self`（fit 保存的自签名证书）。 |
| `cert_file`、`key_file` | | 隧道自己的证书，用于 `cert: "own"`；变化时重新读取。 |
| `client_ca_file` | | 客户端证书必须链接到的 CA 的 PEM，作为令牌之外的第二因素；任何来源都可设置。 |
| `max_conns` | `16` | 同时保持打开的最大连接数，四分之一留给已认证客户端；接受后 5s 内没有发出已认证请求的连接会被关闭。 |

隧道是一个 net/http 服务，不使用 fib 的 worker：校验令牌后，用 HTTP/1.1 反向代理把请求转发到 API 实际绑定的地址，
请求与响应体、服务器发送事件随到随转。API 会再校验一次令牌。API 自己使用 TLS 时，回环链路使用 HTTPS 且不校验 API 的
证书；外部 TLS 才是客户端校验的。

引导配置中的块是 fit 启动时的设置。**API 令牌** 页面把设置写入 store 的 `admin_tunnel` 分区并立即生效，无需重启；store
中的设置优先于块，**恢复为 admin.tunnel** 会删除它们并重新应用块。没有 `admin.store` 时，页面的设置只持续到 fit 重启，
自签名证书每次重启都会变化。

## 证书

- **API 的**（`cert: "admin"`，默认）：隧道提供 `admin.cert_file` 与 `key_file`。这两个文件也使 API 自己使用 TLS；
  两者共用证书。外部工具续期证书后无需重启即可生效，与 API 相同。
- **隧道自己的**（`cert: "own"`）：其 `cert_file` 与 `key_file`，与 API 的相互独立。
- **自签名**（`cert: "self"`）：fit 为 `localhost`、地址中的主机与本机名生成 ECDSA P-256 证书，有效期十年，保存在 store 的
  `admin_tunnel_cert` 分区，页面显示其 SHA-256 **指纹**。客户端把收到的证书与该指纹核对，例如：

  ```sh
  openssl s_client -connect fit.example.com:8443 -servername fit.example.com </dev/null 2>/dev/null |
    openssl x509 -noout -fingerprint -sha256
  ```

  然后像信任任何证书一样信任它或固定它：`openssl s_client -showcerts` 输出可加入客户端信任库的 PEM，自行固定证书的程序则
  自己比较证书的 SHA-256。没有 store 时每次启动都会重新生成，客户端须固定或信任新的证书。

`client_ca_file` 在任何来源下都可以要求客户端证书：程序除令牌外还出示证书，浏览器则需要在其密钥库中有一张证书。

## 检查证书文件

`GET /tls/inspect?cert_file=…&key_file=…`（多对时重复这两个字段），或 `POST /tls/inspect`，请求体为
`{"certificates":[{"cert_file":…,"key_file":…}, …]}`，应答每对证书与私钥文件的内容：名称、主体与签发者、序列号、有效期、
密钥类型、证书链与 SHA-256 指纹，或使其无法加载的错误。一次最多读取 100 对，每个文件至多 1 MiB；私钥只返回类型，不返回内容。
工作台的证书页用它显示已配置的证书、拒绝重复项，都在“保存并应用”之前完成。

## 使用

在本机上直接访问，带令牌（或对没有令牌的回环 API 不带令牌）：

```sh
curl -H "Authorization: Bearer $FIT_TOKEN" http://127.0.0.1:2019/status
```

从另一台主机经隧道：

```sh
curl -H "Authorization: Bearer $FIT_TOKEN" https://fit.example.com:8443/status
```

同一地址与令牌也服务 `fit cluster` 的管理端 API（`/cluster/...`）、管理端对成员的 `admin_api` 访问（把成员的 URL
写成 `https://host:8443`），以及其他任何使用 Admin API 的程序。只能经隧道访问的成员，管理端以隧道的端口按 URL 添加；
成员自己的 `admin.address` 仍留在回环地址。

## 工作台的页面

**账户 → API 令牌** 在令牌表上方有 **管理 API** 卡片：

- **Admin API 监听**：`admin.address`、实际绑定地址、协议以及是否要求令牌；只读，因为地址来自引导配置、修改需要重启。
- **加密隧道**：状态（运行中或关闭、设置来源、绑定地址、自签名指纹、最近的错误）与表单：启用、地址、证书来源（`own` 时
  含文件）、客户端 CA 与连接上限。**保存隧道** 先经审核，随后立即生效；**恢复为 admin.tunnel** 回到引导配置的设置。
  没有 store 保存设置、API 没有令牌（因此暂不能启用隧道）时页面会提示；修改被拒时的 `409`/`400` 也会显示。
- 下方的 **API 令牌** 表签发、列出、修改过期时间并吊销令牌。

**监听** 页在角色监听之下列出两者，**概览** 的监听块也列出它们，各自链接回本页。隧道旁的 **问 AI** 以当前状态启动
`admin-api-access` 技能，解释被拒原因并说明该设置什么（从不包含令牌）。

## 排查

- **`503` “the Admin API has no token”**：隧道已启用，但 API 完全没有令牌。在页面上签发一个，或设置 `admin.token_file`。
- **`401 a valid bearer token is needed`**：请求没有令牌，或令牌错误、过期、已吊销。令牌表显示各自的过期时间与最近使用。
- **`502` “the Admin API could not be reached”**：API 自己的监听没有应答；检查 `admin.address` 与 `GET /status`。
- **证书错误**：自签名证书须固定或信任；`admin` 或 `own` 时客户端需要签发它的 CA。设置了 `client_ca_file` 时，客户端
  还需要自己的证书。
- **`403 the Host field must name a loopback host`**：请求从其他主机直接到达了只监听回环的 API。请使用隧道。
- **修改被拒：`409`** 表示没有令牌时启用；**`400`** 表示地址不是主机和端口、证书来源或其文件不完整、客户端 CA 无法加载，
  或地址已被占用（另一个监听、API 或控制台）。运行中的隧道保持原状。
- **隧道已启用但未绑定**：页面的错误会说明原因（端口被占用、证书无法加载）；修正后再次保存。
