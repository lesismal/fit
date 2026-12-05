Serves a directory over WebDAV (RFC 4918, classes 1 and 2), with fib's `webdav` package: a network
drive for macOS Finder, Windows Explorer and Linux davfs2, a target for rclone, Cyberduck, Joplin,
Obsidian and Zotero to sync to, and a share for Infuse, Kodi and VLC to browse. It answers OPTIONS,
GET, HEAD, PUT, DELETE, MKCOL, COPY, MOVE, PROPFIND, PROPPATCH, LOCK and UNLOCK, over HTTP/1.1, h2
and h3 alike.

Nothing waits on a fib worker for the disk: every file system call a request makes runs on a pool
of goroutines bounded in size and queue, shared by the webdav handlers with the same
`disk_io_timeout`, and a request whose work the pool cannot take up within it (30s) is answered `503`
with `Retry-After`. A PUT is written as it arrives, into a
temporary file beside its target that replaces it only once the body is whole, so a failed or cut
upload leaves the old content; while more than 1 MiB of it waits for the disk, the client's body is
held. A PROPFIND and a GET are written as the client takes them, with no goroutine held while it is
behind.

The directory is opened as an `os.Root`: no request reaches outside it, by `..` or by a symbolic
link that leads out. `prefix` is taken off each request's path and put in front of every href the
handler answers with; when left out it is the route's, as `/dav` for `["/dav", "/dav/*"]`. Names
starting with `.davprops` (where dead properties are kept) and `.fib-webdav-` (temporary files) are
the handler's own, refused with `403`. `dotfiles` is `allow` by default, since Finder writes `._`
and `.DS_Store` files beside those it copies; `deny` answers names starting with a dot `404` and
leaves them out of listings. `read_only` serves OPTIONS, GET, HEAD and PROPFIND and answers every
other method `405`. Locks are held in memory, at most `max_locks` (10000), for at most
`max_lock_timeout` (1h).

Locks are kept by the root, in memory: the routes that serve one directory share them, and they
outlive a reload while a config still serves it. The Admin API lists the roots served, with their
locks and counters (`GET /webdav`), and the locks held (`GET /webdav/locks?root=`), and removes one a
crashed client left (`DELETE /webdav/locks/{token}`); the workbench's WebDAV page shows them, and
shares a directory in a few steps, with the addresses Finder, Windows and Linux mount it at. The
metrics `fit_webdav_requests_total` (by `method`), `fit_webdav_bytes_total` (by `direction`, `upload`
and `download`), `fit_webdav_puts_total` (by `result`, `ok` and `failed`, a failed one given up or
refused by the disk), `fit_webdav_locks` and `fit_webdav_overloaded_total` (answered 503 by the disk
pool) carry the label `root`; `fit_webdav_pool_queued` the pool's `disk_io_timeout`.

An upload is bounded by `limits.max_streamed_body_bytes` (1 GiB), which applies to every listener:
raise it for larger files, and bound this handler's alone with `max_upload_bytes`.

The handler authenticates nobody itself: put `basic_auth`, `client_cert`, `forward_auth` or `jwt`
before it. Basic auth needs HTTPS for Windows, whose WebDAV client refuses it over plain HTTP. A
route of a webdav that is not `read_only`, or has `user_dirs`, without one of them is legal (an open
share on a LAN) but loaded with a warning, which `fit validate` prints.

The user the middleware let in is who the handler serves: locks are taken in their name, so that
another user can neither unlock one nor write under it with its token. `read_only_users` are served
as `read_only` serves everyone; with `write_users`, only they may write, and everyone else, a request
no middleware authenticated included, is served read-only. With `user_dirs`, each user is given
`root/<user>` as the whole share, made on their first request: they reach nothing of anyone else's,
locks included, and a request with no user is answered `403`, as is a user whose name cannot be a
directory's on every platform, or differs only in case from one served before (on macOS and Windows
the two would share a directory). At most 10000 users are given a directory for the life of a
config.

```json route
{
  "match": {"path": ["/dav", "/dav/*"]},
  "middleware": [{"module": "basic_auth", "params": {
    "users": [{"username": "alice", "password_hash": "$2a$14$Zkx19XLiW6VYouLHR5NmfOFU0z2GTNmpkT/5qqR7hx4IjWJPDhjvG"},
              {"username": "guest", "password_hash": "$2a$14$Zkx19XLiW6VYouLHR5NmfOFU0z2GTNmpkT/5qqR7hx4IjWJPDhjvG"}]
  }}],
  "handler": {"module": "webdav", "params": {"root": "/srv/dav", "user_dirs": true, "read_only_users": ["guest"],
    "max_upload_bytes": 10737418240}}
}
```

