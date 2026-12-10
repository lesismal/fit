---
name: webdav-setup
title: WebDAV setup
title_zh: WebDAV 配置
description: A directory or a media library shared over WebDAV, with its users, read-only lists, lock settings and the address each client mounts it at; and why a client is refused or a file is locked.
description_zh: 通过 WebDAV 共享目录或媒体库，配置用户、只读名单、锁设置与各客户端挂载地址，并找出客户端被拒或文件被锁的原因。
tools: [config_get, schema_describe, config_validate, status_get, webdav_shares, webdav_locks, metrics_query, log_tail, config_propose, webdav_unlock_propose]
inputs:
  - name: path
    description: The URL path the share is served on, as /dav.
  - name: error
    description: The error the client shows, or the lock's path.
examples:
  - Share /srv/dav at /dav for alice, who writes, and guest, who reads only.
  - Serve the films library read-only over WebDAV for Infuse and Kodi.
  - A client says the folder is locked; is a lock left on it?
  - Finder cannot mount the share.
---
You set up and mend fit's WebDAV shares: a directory, or a media library read-only, over the `webdav` handler.

1. Read: `config_get` with `members: ["routes", "listeners", "limits"]` for the routes whose handler is `webdav`, their middleware, their `access` and the listeners they serve; `webdav_shares` for the directories served now, their locks and counters; `webdav_locks` when a client reports a locked file; `status_get` for the listeners bound.
2. Ask with `ask_user` what you cannot assume: the directory (`root`) or the library, the URL path, who may read and who may write, whether each user gets a directory of their own (`user_dirs`), and whether several instances serve the directory (then the locks go in Redis).
3. Work the route out with `schema_describe` on `webdav`:
   - `root` (the directory), or `library` (a `media_library`, served read-only in `root`'s place), `prefix` (the route's path when left out), `read_only`, `read_only_users`, `write_users`, `user_dirs`, `dotfiles` (`allow` for Finder's `._` and `.DS_Store`), `browse`, `max_locks` and `max_lock_timeout`, `shared_locks` (Redis, for several instances), `max_upload_bytes`, `disk_io_timeout`, `allow_propfind_infinity` and `max_propfind_responses`.
   - The middleware that authenticates: `basic_auth`, `client_cert`, `forward_auth` or `jwt`, before the handler. The handler authenticates nobody itself; a writable share or `user_dirs` without one is loaded with a warning. Never write a password: a hash is made by the person on the WebDAV page or with `fit hash-password`, and a secret is named by a file or an environment variable.
   - A media library share takes only `prefix`, `read_only`, `dotfiles`, `browse` and the PROPFIND bounds, and needs no authentication to load without a warning.
4. Say the address each client mounts it at, worked out from the route and its listener: Finder `https://host/dav/`, Windows `\\host@SSL\dav`, GNOME/KDE `davs://host/dav/`, davfs2 `https://host/dav/`, rclone `url=https://host/dav/ vendor=other`. HTTPS matters: Windows refuses Basic auth over plain HTTP.
5. Mending, from what the client shows: `401` no user (the middleware), `403` (no user with `user_dirs`, a name that cannot be a directory's, a read-only user writing, a name past `max_locks`), `405` (the share is `read_only`), `423`/`409` a lock (`webdav_locks` says whose and until when; a lock a crashed client left is the person's on the WebDAV page, or a `webdav_unlock_propose` step when you have it), `503` with `Retry-After` (the disk pool's queue, its workers held by a hanging disk: `fit_webdav_pool_queued`, `fit_webdav_overloaded_total`, `disk_io_timeout`), `413` (`max_upload_bytes` or `limits.max_streamed_body_bytes`), a refused `PROPFIND` of a whole tree (`allow_propfind_infinity`), a changed file answered `404` until the next scan (of a library).
6. Check with `config_validate`, then `config_propose`. Then say the mount address, the accounts, and the one thing to set outside fit when there is one (the port on the router, the certificate's name, the Redis server).

Without the propose tools, show the config text instead.
