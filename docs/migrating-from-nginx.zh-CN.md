# 从 nginx 迁移

[English](migrating-from-nginx.md) | [简体中文](migrating-from-nginx.zh-CN.md)

fit 保留了 nginx 擅长的东西——事件循环和每个连接很小的开销——改变的是配置方式：一份结构化的配置，运行前先检查，通过
Admin API 原地修改而无需 reload。它自己的格式 [.conf 文件](reference/fit.zh-CN.md) 像 nginx 的配置一样由指令块组成，但
指令就是 fit 自己的字段；一份配置可以像 nginx 用 `include` 那样分散在多个文件和目录中。本指南把 nginx 的指令对应到 fit 的配置；每个字段见 [配置参考](reference/config.zh-CN.md)。

## 先转换

`fit adapt` 可以转换 nginx 配置的常用子集，并列出它略过的指令及其行号：

```bash
fit adapt -from nginx -c nginx.conf -to fit -o fit.conf
fit validate -c fit.conf
```

它转换 `http` 块中的 server（`listen`、`server_name`、`ssl_certificate`）、其中的 location（精确、前缀、`^~` 和正则，
可嵌套），以及其中的 `proxy_pass` 和 `upstream` 块、`root`、`alias`、`index`、`try_files`、`return`、`rewrite`、
`limit_req` 与 `limit_req_zone`、`client_max_body_size`、`add_header`、取字面值的 `proxy_set_header`、`gzip`，以及
`error_log` 和 `access_log`。
请阅读它报告的内容，再参照下面的表格手工补全配置。`auth_basic` 保护的内容在换成带用户的 `basic_auth` 中间件之前一律回答
401，以免密码保护的内容对所有人开放；OpenResty 的 `*_by_lua_block` 块会被略过，并按行号报告。

其余部分可交给工作台助手的技能 `migrate`：先用转换器，再处理它剩下的内容，合并进运行中的配置，生成一个提案，并列出无法迁移的项
（见[控制台](console.zh-CN.md#迁移与安全审查)）。

## 各部分的对应

| nginx | fit |
| --- | --- |
| `server { listen 8080; }` | 一个 listener：`listener web { address :8080; protocols http/1.1 h2c }` |
| 带 `ssl_certificate` 和 `ssl_certificate_key` 的 `listen 443 ssl http2;` | `protocols http/1.1 h2` 且带 `tls { certificates { cert_file ...; key_file ... } }` 的 listener；加上 `h3` 即启用 HTTP/3 |
| `server_name a.example *.example;` | `site a.example *.example { ... }`，或路由的 `match.host`；`*.` 代表一个标签，`**.` 代表一个或多个 |
| `location = /x` | `match.path: ["/x"]` |
| `location /x/` | `match.path: ["/x/*"]` |
| `location ~ \.php$` | `match.path_regexp: ["(?i)\\.php$"]`：PHP 脚本的路由不区分大小写，见下文；转换器把含 `\.php` 的 `~` 正则这样写，并给出提示 |
| `proxy_pass http://app;` 与 `upstream app { server ...; }` | `handler proxy { upstream app }`，以及 `upstream app { addresses ... }` |
| `least_conn;`、`ip_hash;`、`hash $cookie_x;` | upstream 的 `load_balancing`：`least_conn`、`ip_hash`、带 `hash_key` 的 `cookie_hash` |
| `server ... weight=3 max_fails=2 fail_timeout=10s;` | `weights`、`max_fails`、`fail_timeout` |
| `server ... backup;` | proxy 的 `failover`：另一个 upstream，在第一个没有可用后端时使用 |
| `proxy_connect_timeout`、`proxy_read_timeout` | `connect_timeout`、`response_header_timeout` 和 `response_idle_timeout` |
| `keepalive 32;` | `max_idle_conns`（默认 32） |
| `proxy_set_header`、`add_header` | `headers` 中间件的 `request` 和 `response` |
| `root`、`alias`、`index`、`try_files`、`autoindex on;` | `static` 处理器的 `root`、`strip_prefix`、`index`、`try_files`、`browse` |
| `return 301 https://$host$request_uri;` | `redirect` 中间件：`{"status": 301, "to": "https://{host}{uri}"}` |
| `rewrite ^/old/(.*)$ /new/$1;` | `rewrite` 中间件的 `regexp` 和 `replacement` |
| `return 200 "ok";` | `respond` 处理器 |
| `gzip on;`、`gzip_comp_level`、`gzip_min_length` | `compress` 中间件，还支持 zstd 和 brotli；`gzip_level`、`min_bytes` |
| `limit_req_zone` 与 `limit_req` | `rate_limit` 中间件：`rate`、`burst`、`key` |
| `limit_conn` | `concurrency_limit` 中间件 |
| `client_max_body_size 10m;` | `body_limit` 中间件，或对所有 listener 生效的 `limits.max_streamed_body_bytes`（默认 1 GiB） |
| `auth_basic` 与 `auth_basic_user_file` | `basic_auth` 中间件，使用 bcrypt 哈希（`fit hash-password`） |
| `auth_request` | `forward_auth` 中间件 |
| `proxy_cache_path` 与 `proxy_cache` | `cache` 中间件：`zone`、`max_bytes`，以及磁盘层 `disk` |
| 带 `fastcgi_param` 的 `fastcgi_pass` | `fastcgi` 处理器，PHP 的参数已为你设好 |
| `stream { server { listen 5432; proxy_pass db; } }` | 一个 `tcp`（或 `udp`）listener，以及指向它和某个 upstream 的 service |
| `ssl_preread` 与 `map $ssl_preread_server_name` | service 的 `server_names`，按 SNI 透传 TLS |
| `access_log /var/log/access.log buffer=32k flush=5s;` | `access_log` 的 `output`、`buffer_bytes` 和 `flush_interval`；fit 的每行是 JSON、text 或 line，字段是 fit 自己的，因此 `log_format`、指定的格式和 `if=` 不转换，且只有一个访问日志，记录每个请求 |
| `error_log /var/log/error.log warn;` | `log` 的 `output` 和 `level`：`notice` 对应 `info`，`crit`、`alert`、`emerg` 对应 `error`；不写级别时与 nginx 一样为 `error`。整个进程只有一个日志，可用 `log.levels` 按 logger 分别设级别 |
| `nginx -s reload` | SIGHUP、`fit run -watch`，或 Admin API 的 `POST /load` |

## 行为上的不同

- **路由如何匹配。** nginx 先试精确 location，再找最长前缀，然后按顺序试正则。fit 先看 `priority`，再看最具体的 host，然后
  是 path，再然后是设置了最多其他匹配器的路由；正则和其他匹配器一样只是匹配器之一。要让某个路由优先，给它设 `priority`。
- **没有变量。** fit 没有 `$变量` 和 `if`。匹配用 `match`（host、path、方法、请求头、查询参数、远端地址，或组合它们的
  `expr`）；跳转和重写使用各自的占位符（`{host}`、`{uri}`、`$1`）。
- **默认 HTTPS。** 没有 listener、路由带域名的配置会在 443 上以 Let's Encrypt 的证书提供 HTTPS，80 上的 HTTP 跳转过去。
  写出 listener，或设置 `auto_https.disable`，即可保持 nginx 的行为。
- **健康检查与可变的 upstream。** 内置主动健康检查（`health_check`），upstream 还可以来自 Docker、Consul、etcd 或
  Kubernetes（`providers`）。
- **上限默认开启。** 连接数、请求头和请求体大小、待发送字节数以及每个 upstream 的超时都有安全的默认值；用 `limits` 和
  upstream 的字段修改。
- **不提供点文件。** `static` 和 `fastcgi` 处理器对含有以点开头的段的路径（如 `/.git/config`、`/.env` 或 `/.htpasswd`）
  返回 404，相当于 `location ~ /\. { deny all; }`，但 `/.well-known/` 除外；`dotfiles: allow` 会像 nginx 默认那样提供它们。在 Windows 上，形如 8.3 短文件名的段（如 NTFS 可能给 `.git` 的 `GIT~1`）也返回 404；无论 `dotfiles` 如何设置，Windows 会当作另一个文件或设备打开的段都返回 400：数据流（`x.php::$DATA`）、以点或空格结尾的名称（`x.php.`）以及保留设备名（`NUL`、`CON.php`）。
  在所有系统上，`fastcgi` 对含反斜杠的脚本路径返回 400（Windows 把反斜杠当作分隔符，`/a%5C.git%5Cx.php` 会运行 `a\.git\x.php`）。
- **扩展名的大小写。** 在不区分大小写的文件系统上（Windows 的 NTFS、macOS 的 APFS 默认如此），区分大小写的 `\.php$`
  路由匹配不到 `/x.PHP`，而文件系统会为它打开 `x.php`。因此 PHP 路由写成 `(?i)\.php$`；同一 root 上的 `static`
  另外对写法与磁盘上名称不一致的路径，以及扩展名（不论大小写）为 `fastcgi` 的 `split_path` 所列扩展名的文件返回 404，
  从不以文本返回脚本源码。
- **不转换**：Lua、`njs`、`map`、`geo`、`split_clients`、`mirror`（fit 的 proxy 有自己的 `mirror`）、`sub_filter`、
  邮件代理以及 nginx 的各种模块。WebAssembly 插件（`wasm`）和用 `fit build` 编入的模块取代这些扩展。
