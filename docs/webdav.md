# WebDAV

[English](webdav.md) | [简体中文](webdav.zh-CN.md)

fit's `webdav` handler serves a directory over WebDAV (RFC 4918, classes 1 and 2) with fib's
`webdav` package: a network drive for macOS Finder, Windows Explorer and Linux file managers, a
target rclone, Cyberduck, Joplin, Obsidian and Zotero sync to, and a share Infuse, Kodi and VLC
browse. It answers every WebDAV method over HTTP/1.1, HTTP/2 and HTTP/3, and passes litmus, the
WebDAV conformance suite, through fit: 104 tests of 104, behind `basic_auth`, under a prefix and in
a user's own directory.

The handler authenticates nobody itself: the route's middleware does (`basic_auth`,
`forward_auth`, `jwt` or `client_cert`), and the handler serves the user it let in. Every parameter
is in [the configuration reference](reference/config.md) under `webdav`.

## A share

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

`fit hash-password` makes the hashes. The URL path the share is served under is the route's,
`/dav` here, or `prefix` when the route matches otherwise. The workbench's **WebDAV** page writes
such a route in a few steps (a directory, a path, users and their passwords, who reads only), shows
the addresses each client mounts it at, and saves it as any change is saved, after the review.

A writable share on a route that no middleware authenticates is legal, for a trusted network, and
is loaded with a warning (`fit validate`, `fit run`, the Admin API).

## Who may do what

- **Locks are the user's**: a lock is taken in the name of the user the middleware let in, and
  another user can neither unlock it nor write under it with its token.
- **`read_only`** serves OPTIONS, GET, HEAD and PROPFIND and answers every other method 405, and
  reports WebDAV class 1, with which Finder and Explorer mount the share read-only.
  **`read_only_users`** are served so; with **`write_users`**, only they may write, and everyone
  else, a request no middleware authenticated included, reads only.
- **`user_dirs`** gives each user `root/<user>` as the whole share, made on their first request:
  they reach nothing of anyone else's, locks included. A request with no user is answered 403, as
  is a user whose name cannot be a directory's on every platform (empty, starting with a dot,
  holding `/`, `\`, a control character or one of `<>:"|?*`), or differs only in case from one
  served before, since on macOS and Windows the two would share files. At most 10000 users are
  given a directory for the life of a config.
- **`dotfiles`** is `allow` by default, since Finder writes `._` and `.DS_Store` files beside those
  it copies; `deny` hides names starting with a dot (404, and left out of listings). Names starting
  with `.davprops` (dead properties) and `.fib-webdav-` (temporary files) are the handler's own and
  answered 403 either way.
- **`browse: false`** answers a browser's GET of a directory 403; WebDAV clients list with PROPFIND,
  which it leaves alone.

## A media library

`library` serves a `media_library` read-only, in `root`'s place, for Infuse, Kodi, VLC and the like
to browse and play over WebDAV:

```json
{"match": {"path": ["/media", "/media/*"]},
 "middleware": [{"module": "basic_auth", "params": {"users": [{"username": "tv", "password_hash": "$2a$14$..."}]}}],
 "handler": {"module": "webdav", "params": {"library": "films"}}}
```

- **What is there**: the files of the items that can be served, their renditions, audio, subtitles
  and posters, at their paths under their roots, the roots merged into one tree (a path two roots
  hold is the first root's). Sidecars, files the library does not list and items that failed to probe
  are not there.
- **Listings come from the catalog**, not the disk: a PROPFIND or a directory's listing touches no
  disk, and the tree changes as each scan ends. A file is read on the library's file pool, opened as
  the vod handler opens one: one changed since the scan is answered 404 until the next scan, one whose
  path now leads out of its root 403. When the pool cannot take the read up within `file_timeout`,
  its queue full or its workers held by a disk that hangs, the request is answered 503 with
  `Retry-After`, as it is before the library's first scan ends.
- **Read-only**: OPTIONS, GET, HEAD and PROPFIND, and `DAV: 1`, so clients mount it read-only. Only
  `prefix`, `read_only`, `dotfiles`, `browse` and the PROPFIND and XML bounds apply; `root`,
  `user_dirs`, the user lists, `shared_locks`, the lock and upload bounds and `disk_io_timeout` are
  refused with it.
- A route serving a library needs no authentication to load without a warning, as it changes
  nothing; whether anyone may read the library is the route's to say, as for any share.

## Clients

| Client | Address | Notes |
| --- | --- | --- |
| macOS Finder | Go → Connect to Server, `https://host/dav/` | Writes `._` and `.DS_Store` files: keep `dotfiles: allow` |
| Windows Explorer | Map network drive, `\\host@SSL\dav` | Basic auth over HTTPS only; files over 50 MB need the client's `FileSizeLimitInBytes` registry value raised |
| GNOME Files, KDE Dolphin | `davs://host/dav/` | |
| davfs2 | `mount -t davfs https://host/dav/ /mnt/dav` | Takes a lock for each file it opens: keep `max_locks` (10000) high enough |
| rclone | `rclone config create dav webdav url=https://host/dav/ vendor=other` | Relies on ETags and modification times, which the handler gives |
| cadaver, Cyberduck, sync apps | `https://host/dav/` | |

The workbench's WebDAV page works these addresses out from the route and its listener.

## The disk and the limits

Nothing waits on a fib worker for the disk: every file system call a request makes runs on a pool
of goroutines bounded in size and queue. A request whose work the pool cannot take up within
`disk_io_timeout` (30s), its queue full or its workers held by a disk that hangs, is answered 503
with `Retry-After`. An upload is written as it arrives, into a temporary file beside its target
that replaces it only once the body is whole, so a failed or cut upload leaves the old content; a
client faster than the disk is held back. A PROPFIND and a GET are written as the client takes
them. The directory is reached through `os.Root`: no request gets outside it, by `..` or by a
symbolic link.

An upload is bounded by `limits.max_streamed_body_bytes` (1 GiB by default), which applies to
every listener: raise it for larger files, and bound this handler's alone with `max_upload_bytes`. A
PROPFIND of a whole tree (Depth infinity) is refused unless `allow_propfind_infinity` is set, and
answers at most `max_propfind_responses`.

## Locks

Locks are kept in memory, by the directory served: the routes that serve one directory share
them, and they outlive a config reload while a config still serves it. At most `max_locks` are held,
each for at most `max_lock_timeout` (1h) without a refresh. The workbench's WebDAV page lists them,
and removes one a client that crashed left behind.

Each instance keeps its own locks unless they are shared. When several instances of fit serve one
directory, on NFS say, behind a load balancer, keep the locks in Redis with `shared_locks`, so that
a file a client locked through one instance cannot be changed through another:

```json
{"module": "webdav", "params": {"root": "/mnt/nfs/dav", "shared_locks": {
  "name": "team-dav", "redis": {"address": "10.0.0.5:6379", "password_file": "/etc/fit/redis.pw"}
}}}
```

- **Redis 6.2 or later, or Valkey**, a standalone server or a primary, not Redis Cluster. Each lock
  operation, a LOCK, an UNLOCK, a refresh or the check a change makes, is one Lua script run, so it is
  atomic across instances, and a lock expires on Redis's clock, whatever the instances' clocks say.
  Its `maxmemory-policy` must be `noeviction`; `max_locks` bounds the locks of every instance
  together.
- **`name`** says which directory's locks these are: every instance serving the directory sets the
  same one. It is the root's absolute path when left out, enough when every instance mounts the
  directory at the same path. Keys start with `prefix` (`fit/webdav/`), then the name.
- **When Redis cannot be reached** within `request_timeout` (2s), a change, LOCK, UNLOCK and a refresh
  are answered 503 with `Retry-After`, never served as if nothing were locked; GET and PROPFIND go on
  (PROPFIND shows no locks then). After a failure the instance waits a second before it asks Redis
  again, answering 503 at once meanwhile, rather than hold every request for the timeout.
- **A change already under way** on one instance when a LOCK is granted through another finishes, as
  it would had it ended just before the lock; the check and the change are one step on each instance,
  not across them.

Without `shared_locks`, send a client's writes to one instance, with sticky sessions. A fit cluster's
manager does not take part either way: the locks are the data plane's, between the instances and
Redis.

## Operating

The Admin API, behind its token:

| Method and path | What it does |
| --- | --- |
| `GET /webdav` | The directories served: their routes, locks and bound (with `locks_in`, `memory` or `redis`, whose count is every instance's), requests by method, bytes uploaded and downloaded, uploads that replaced their target and those that failed, and requests refused for the disk |
| `GET /webdav/locks[?root=]` | The locks held: path, token, depth, scope, user, owner and expiry |
| `DELETE /webdav/locks/{token}` | Remove a lock, whoever holds it |
| `POST /hash-password` | The bcrypt hash of a password, as the workbench's share wizard asks for |

The metrics, by `root`: `fit_webdav_requests_total` (by `method`), `fit_webdav_bytes_total` (by
`direction`, `upload` and `download`), `fit_webdav_puts_total` (by `result`, `ok` and `failed`),
`fit_webdav_locks` (every instance's with `shared_locks`, as the last lock operation found them),
`fit_webdav_overloaded_total`; and `fit_webdav_pool_queued`, by the pool's
`disk_io_timeout`. Each request is in the access log too, its method as the client sent it
(PROPFIND, MOVE and the rest).

## The assistant

The [assistant](console.md#webdav) reads the running shares and their locks with two read tools, and
removes a lock a crashed client left with a propose tool:

| Tool | Level | What it does |
| --- | --- | --- |
| `webdav_shares` | `read` | the directories served now: each root, where its locks are kept (`memory`, or `redis` with `shared_locks`), the locks held against `max_locks`, the routes serving it, requests by method, bytes uploaded and downloaded, uploads that replaced their target and those that failed, and the 503s of a busy disk |
| `webdav_locks` | `read` | the locks held: root, path, id, depth, scope, the user whose lock it is, its owner, and when it ends unless refreshed |
| `webdav_unlock_propose` | `propose` | locks removed, by id, through `DELETE /webdav/locks/{token}` when the person applies the proposal |

A share's settings, its users and its read-only lists are the config's: the assistant reads them with
`config_get` on `routes`. A lock's token reaches the model as the lock's `id`; a password hash never
does. The skill `webdav-setup` sets a share up from a description (a directory or a media library, the
users, the read-only lists, `user_dirs`, `shared_locks`) and finds why a client is refused (`401`,
`403`, `405`, `413`, `423`, a `503` from the disk pool, a refused `PROPFIND` of a whole tree); the
WebDAV page's shares and locks have **Ask AI** buttons that run it.

## Tested

The handler's tests drive every method under a prefix, users, user directories, read-only users,
the limits, and a disk that hangs (503 within the timeout). With Redis in Docker: the shared locks
answer as fib's in-memory ones do, through two instances in turn; two handlers serving one directory
guard each other's locked files; and a Redis that stops answering gets 503 within the timeout, its
locks still held once it is back. Through a running fit
(`test/e2e/webdav_test.go`): 12 MiB uploads, by length and chunked, over HTTP/1.1 and h2c; uploads
past the limit answered 413, the target left as it was; a slow uploader and a slow downloader while
others are served; uploads, downloads and a PROPFIND of 3000 entries cut midway, with no temporary
file left. A media library's view (`library_test.go`): the tree of the catalog with two roots merged,
reads with Range and the ETag PROPFIND gives, every change 405, a changed file 404 until the next
scan, a removed one gone with it, and a held pool answered 503 within `file_timeout`. CI's `webdav-clients` job runs litmus (every suite), rclone and cadaver against the fit
binary (`FIT_WEBDAV_CLIENTS=1 go test -run TestWebDAVClients ./test/e2e`, with them on the PATH).
