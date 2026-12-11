# The console and the store

[English](console.md) | [简体中文](console.zh-CN.md)

Config examples, in .conf, in [fit-examples](https://github.com/lesismal/fit-examples): [console](https://github.com/lesismal/fit-examples/blob/main/console/fit.conf), [admin](https://github.com/lesismal/fit-examples/blob/main/admin/fit.conf).

fit can keep its config encrypted in a file of its own, the **store**, and serve a **console**: web
pages behind a user name and password from which every part of the config is read and changed. The
two are `admin.store` and `admin.console`, beside the [Admin API](reference/config.md#admin-api) in
`admin`; either works without the other, and together a config changed in the console runs at
once, is sealed in the store, and is what fit starts from next time. The design is
[decision 027](decisions/027-console-and-store.md).

- [Two files](#two-files)
- [The store](#the-store)
- [fit store export and import](#fit-store-export-and-import)
- [fit run -admin](#fit-run--admin)
- [Importing and exporting the config](#importing-and-exporting-the-config)
- [The console](#the-console)
- [Users and fit hash-password](#users-and-fit-hash-password)
- [Logins and sessions](#logins-and-sessions)
- [API tokens](#api-tokens)
- [The pages](#the-pages)
- [Checking the running config](#checking-the-running-config)
- [Limits and timeouts](#limits-and-timeouts)
- [Managing other fits](#managing-other-fits)
- [Roles' pages](#roles-pages)
- [The workbench's modules](#the-workbenchs-modules)

## Two files

A file cannot hold the password that opens it, so a config with a store is in two files:

- the **bootstrap file**, the one `fit run -c` names, in clear text and in any of fit's formats. It
  holds `admin`: the Admin API, `admin.store` (where the store is and its password) and
  `admin.console` (where the console listens and who may log in);
- the **store**, sealed with the password. It holds the rest of the config, everything but
  `admin`: the **base config** fit runs from, before providers are merged into it.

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

The first time fit starts with this file there is no store yet: `listeners` and `routes` are its
first content, the store is written at once, and fit says
`the config of fit.json is kept in the store /var/lib/fit/fit.store from now on`. From then on the
store is merged onto the bootstrap file at each start, the store's values winning: objects are
merged member by member, and a list or a value the store holds replaces the file's whole (so the
store's `listeners` and `routes` are what runs). A member only the file sets is kept, and the merged
config is written back to the store, with `the store ... merged onto ...` said. To start again from
the file, remove the store. *(Changed 2026-11-04: the file's members were left out before.)*

`admin`'s settings, the store's and the console's included, are read when fit starts; a change to
them takes effect when fit restarts.

## The store

| Field | Default | |
| --- | --- | --- |
| `path` | | Required. The store's file. |
| `password` | | The password, written in the bootstrap file. |
| `password_file` | | A file holding the password, its surrounding spaces trimmed. |
| `password_env` | | An environment variable holding the password. |

Exactly one of `password`, `password_file` and `password_env` is set; an empty file or an unset or
empty variable stops fit from starting. A password written in the bootstrap file protects a store
copied away from it, in a backup or a disk image, not one read on the same machine; the other two
keep it out of the file, as `token_file` keeps the Admin API's token out.

**What is kept.** Every config applied, from the console, the Admin API (`PUT`, `PATCH`, `DELETE`,
`POST /load`), a rollback or a role's pages, is written to the store once it runs. A config that
cannot be written still runs, and its result carries the warning
`the config runs, but was not saved to the store`. SIGHUP reads the store again and applies it, as
after `fit store import`; `-watch`, which watches config files, is refused with a store.

**`admin` is never in the store, and never shown.** The bootstrap file's `admin` is put into every
config as it loads, after providers are merged, but not into the base config, so `GET /config`,
`/versions` and `/config/effective` hold no password, hash or key path. A config sent with `admin`
is refused while there is a store: `admin` comes from the bootstrap file alone.

**The format** is fit's own, `fitstore`. A 59-byte header (the magic `FITSTORE`, the version,
Argon2id's settings, a salt and a nonce), then a JSON payload sealed with XChaCha20-Poly1305, the
header as its additional data. Version 2, which fit writes, seals
`{"config": <the base config>, "users": [{"username", "password_hash"}]}`: the console users whose
passwords changed from the pages, beside the config. Version 3 adds `"sections"`, named JSON values
other parts of fit keep there, as the [assistant](#the-assistant)'s settings and model API keys; a
store is written as version 3 only while it keeps a section, so one without stays readable by a fit
that predates them, and an export never holds sections. A version 1 store, which seals the config
alone, is still read, and is written as version 2 or 3 from then on. The key is derived from the password with
Argon2id (time 3, 64 MiB, 4 threads) once, when fit starts; each write takes a new nonce, so writes
cost no derivation. A write goes to a temporary file beside the store, made 0600, synced and renamed
over it, so a crash leaves the old store or the new one, never half of one. A file imported through
the Admin API or the pages may ask for at most twice those settings (time 6, 128 MiB, 8 threads),
and one is opened at a time; another import of a store file meanwhile gets `503`.

**A store that does not open**, by a wrong password or a changed byte, stops fit from starting, and
is not overwritten. Losing the password loses the store: keep a copy made with `fit store export`
somewhere safe.

## fit store export and import

```text
fit store export -c <bootstrap file>
fit store import -c <bootstrap file> <config file or directory>...
```

Both read the bootstrap file's `admin.store` for the store and its password; `-c` is `fit.json`
when left out, as for `fit run`.

- **`export`** prints the config the store holds, as JSON, `admin` aside. A store not written yet is
  an error.
- **`import`** reads the files given, in any of fit's formats and as many as `fit run` takes,
  checks the config they make as `fit validate` does, with the bootstrap file's `admin` put in, and
  seals it as the store, replacing what it held, with a new salt. A config that sets `admin` is
  refused: `admin` stays in the bootstrap file. The old store need not open, so import is also how
  the password changes.

A running fit does not see an import until it reads the store again: send it SIGHUP.

To change the password:

```sh
fit store export -c /etc/fit/fit.json > /root/fit-config.json
# change admin.store's password, password_file or password_env, or what it holds
fit store import -c /etc/fit/fit.json /root/fit-config.json
rm /root/fit-config.json
kill -HUP "$(pidof fit)"    # or restart fit
```

## fit run -admin

`fit run -admin` turns the Admin API and the console on with no config for them, for a first start
or a machine set up from the console:

```bash
fit run -admin                       # fit.json when there is one, or no config at all
fit run -admin -c site.yaml -timeout 30m
```

- `admin` and `admin.console` get their defaults where the config leaves them out (the Admin API on
  127.0.0.1:2019, the console on 127.0.0.1:2020). With no `admin.console.users`, the user `admin`
  logs in with the password `admin`.
- That password is **temporary**: it must be changed within `-timeout` (30m when left out),
  counted from the start. Until it is changed, a login with it opens only the "change the default
  password" page: every other console endpoint answers 403 with `"must_change_password": true`,
  and the Admin API answers every request 403. After `-timeout` the password no longer logs in
  (401, `"password_expired": true`), and fit must be restarted with `-admin` to set it in time.
  The new password must differ from `admin`, and is kept in the store, so a restart logs in with it
  and asks for nothing.
- The config is kept in a store, which every change from the pages is written to. Without
  `admin.store`, the store is the file beside the config with `.store` for its extension
  (`site.yaml` gives `site.store`, `fit.json` or no config gives `fit.store`), and its password is
  `$FIT_STORE_PASSWORD` or, without it, the **key file** beside the store, the store's path with
  `.key` added (`site.store.key`), made 0600 with a random key when neither exists yet. Keep the key
  file with the store: a store copied elsewhere opens with it, or with `$FIT_STORE_PASSWORD` set to
  its contents.
- A config with only `admin.console` and no listener or route is valid, so that fit can start with
  nothing to serve yet.

`-c` takes a `.store` file too, at most one, beside config files or alone: `fit run -c site.store`
runs what the store holds, and `fit run -c base.yaml -c site.store` merges it onto `base.yaml` as
above; the store is then the one written to (`admin.store`'s password still applies when the files
set it). A `.store` beside the config files is used whether or not `-admin` is given, once it
exists. `fit store export` and `fit store import` take the same `-c`.

## Importing and exporting the config

The console's Global menu has an **Import / Export** page for the whole config, and every config
page that edits part of it has **Export** and **Import** buttons beside its format tabs, for that
part only. The formats are `.conf`, `.yaml`, `.json` and `.store`, the fitstore format: a `.store`
export is sealed with a password given in the dialog, or with the running store's key when none is
given (it then opens with the key file or `$FIT_STORE_PASSWORD`). A whole-config `.store` export
holds the console users whose passwords changed too, so that `fit run -c backup.store -admin`
elsewhere restores both. An import is applied at once, through the path every save takes, and saved
to the store; with a page's members, those are taken from the file and the rest of it is ignored.
`admin` is never exported or imported.

Both are Admin API endpoints, which the console calls in process:

| Endpoint | |
| --- | --- |
| `POST /config/export` | Body `{"format": "conf"\|"yaml"\|"json"\|"store", "members": [...], "password": "..."}`; answers the file, with `Content-Disposition`. |
| `POST /config/import?format=...&members=a,b` | Body the file (`text/plain`, or `application/octet-stream` for `store`), `Fit-Store-Password` for a store with a password of its own, `If-Match` optional; answers as `PUT /config/text`. |

## The console

| Field | Default | |
| --- | --- | --- |
| `address` | `127.0.0.1:2020` | The host and port the console listens on. |
| `cert_file`, `key_file` | | PEM files with the console's certificate (and intermediates) and its key; with them the console is served over TLS 1.2 or later. Set both or neither. |
| `users` | | Required. Who may log in: at least one, each a `username` and a `password_hash`. |
| `session_timeout` | `30m` | How long a login lasts without a request. |
| `session_lifetime` | `12h` | How long a login lasts at most, however busy. |
| `max_sessions` | 64 | The most logins kept at once; one more ends the oldest. |
| `access` | | The client addresses the console serves, an [allow and deny list](reference/config.md#access) deciding before the global `access`, which applies to the console too: a refused connection is closed as soon as it is accepted. It follows every config applied, without a restart. `"allow": ["127.0.0.1", "::1"]` keeps local access whatever the global access says. |
| `max_conns` | 32 | The most connections open at once, a quarter of them kept for those with a login. When they are taken, a new connection closes the oldest of those without one, of the client holding the most of them (the host's own clients counting as one), rather than being refused; it is closed as soon as it is accepted only when every connection has a login, or when its client already holds its share (a quarter of them, an IPv6 client by its /64), but for loopback clients. |

**An address that is not a loopback one needs `cert_file` and `key_file`**, so that passwords never
cross a network in the clear; `fit validate` refuses one without. On a loopback address TLS is
optional, as for a console reached through an SSH tunnel.

The console serves the **workbench**: one page with a flat menu on the left, the config's modules and
each running role's as peers in it (the global pages first, then the protocols), each module's pages
under it, and the page picked on the right. Its config module edits the config; and every
[LLM](llm.md) and [tunnel](tunnel.md) role running in the same fit shows beside it as a module of its
own, with every page the role's own console has, behind the one login.

The console is a binding of its own on the listeners' fib engine, as the roles' pages are, not one of
the config's listeners: a config whose listeners fail to bind leaves it reachable to fix them. Its
requests are served on fib's workers and nothing there blocks: a password is checked, and each Admin
API call made, on the console's own bounded pool. It calls the Admin API's handlers in process,
behind its own logins, so both apply configs by the one path and with the same checks; the Admin API
keeps its own address, `token_file` and rules, and listens too. The console needs no store: without
one, it changes the running config as the Admin API does, in memory, and a restart starts from the
config files again.

## Users and fit hash-password

A user is a name and a bcrypt hash; a password is never written in clear text. `fit hash-password`
prints a password's hash. From a terminal it asks for the password twice, showing a `*` for each
character typed, and stops if the two differ; otherwise it reads the first line of standard input.
It never takes the password from its arguments, which other users of the machine could see:

```sh
$ fit hash-password
Password: ****************************
Confirm password: ****************************
$2a$10$...
$ echo 'correct horse battery staple' | fit hash-password
$2a$10$...
```

`-cost` sets bcrypt's cost (10 by default; each one more doubles a check's time). A password is at
most 72 bytes, bcrypt's limit, and not empty. The same hashes serve `basic_auth`. `fit validate`
refuses a `password_hash` that is not a bcrypt hash, an empty user name and a name listed twice.

**Changing a password.** The pages' Account module changes the signed-in user's password, with the
current one, and lets any console user set another user's password (every console user is an
administrator). A new password is non-empty and at most 72 bytes; it is hashed with bcrypt on the
console's pool and written beside the config in the store, replacing that user's password from the
bootstrap file. The change ends that user's other sessions (the caller's own stays) and is recorded
in the `admin` log. Without `admin.store` there is nowhere to keep it: the pages say so and the
endpoints answer `409`. The users and their first hashes stay in the bootstrap file's
`admin.console.users`; the users of a role's pages change with the config.

## Logins and sessions

- **Checking a password.** A name that is not a user is checked against a dummy hash, so the time
  taken does not tell names apart; at most two checks run at once, the rest wait. Logins are
  checked on a pool of their own (1 running, 16 waiting, then `503`), so logins cannot hold up
  logged-in users' requests.
- **Lockouts.** A client address that fails 5 times in 15 minutes is refused for 15 minutes, with
  `429` and `Retry-After`; each further lockout it earns before it has been quiet for 15 minutes
  lasts twice as long, up to an hour. An IPv6 address counts by its /64. One check from an address
  runs at a time, so guesses sent at once cannot slip past the count; another sent meanwhile gets
  `429`. The table of addresses holds 4,096 at most; filling it never ends a lockout early, and while
  it is full of addresses locked out, new ones are refused until the first lockout ends.
- **Slowed users.** A user whose password fails 10 times in a row, from any addresses, has its
  checks refused for 2 seconds, then twice as long after each further failure, up to 5 minutes
  (`429`, `Retry-After`). The right password, once the wait is over, works and ends the count, and so
  do 15 minutes without a failure; names that are no user's share one count. Guessing from many
  addresses is so held to one guess every 5 minutes, and keeps the user out for 5 minutes at most
  after a guess. A refused login's `429` carries `{"error", "retry_after"}`, the seconds to wait.
- **Sessions.** A login gives a session: 32 random bytes in the cookie `fit_console_<port>` (the console's port, so that consoles
  of several fits on one host keep their logins apart), `HttpOnly`,
  `SameSite=Strict`, and `Secure` over TLS. The console keeps only its SHA-256, and ends it after
  `session_timeout` without a request, after `session_lifetime` in all, at logout, or when
  `max_sessions` is passed and it is the oldest. Sessions are in memory: a restart logs everyone
  out.
- **Other web pages.** Every request but a read carries the session's CSRF token in `X-Fit-Csrf`,
  or gets `403`; a request whose `Origin` is not the console's own gets `403`. Pages are sent with a
  Content-Security-Policy that allows their own files only and `frame-ancestors 'none'`,
  `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, and over TLS
  `Strict-Transport-Security`; API answers carry `Cache-Control: no-store`.

The `admin` logger records who logged in and from where, each failed login, each logout, and each
change a user made with the config version it applied.

## API tokens

The **Account → API tokens** page issues the Admin API's own tokens: named credentials a program
sends as `Authorization: Bearer <token>` to the Admin API, and so to the cluster management
endpoints a manager serves under `/cluster/`, for `fit cluster`, an automation, or the `admin_api`
credentials a manager keeps for a member. The same page has an **Admin API** card: the API's own
listener, read only, and its encrypted tunnel, which it enables, changes and applies at once so
that the API can stay on loopback while programs reach it over TLS ([the Admin API and its
tunnel](admin-api.md)). The tunnel's changes are part of `admin`, which the assistant reads and
never proposes. A token is shown once, when it is made, and only its
SHA-256 is kept, in the store's `api_tokens` section; the page lists the tokens with their expiry
and last use, changes an expiry and revokes one. Without `admin.store` there is nowhere to keep
them: they last until fit restarts, and the page says so.

A token is a cluster-wide administrator's credential, as `admin.token_file`'s is: whoever holds one
can change the manager's config and the members' credentials, so the page says to keep it secret.
On a manager whose cluster has roles, only a cluster-wide admin may change the manager's own config
and credentials, and its tokens are among them.

While the API has a token, `token_file`'s or one made here, every request must carry one:

```sh
curl -H "Authorization: Bearer fitad1.0123456789abcdef..." https://fit.example.com:2019/status
```

With neither, the API is reached by loopback clients without a token, as it was, and its `Host`
field must name a loopback host. Making the first token ends that: every request asks for one from
then on, and revoking the last (or a restart without a store) returns the API to open on loopback.
A token expires never, at a time, or after a lifetime (`720h`, `30d`); an expired or revoked token
is refused at its next request. The last use the page shows (the time and the
address) is kept in memory, so it starts again at each restart.

The endpoints are the Admin API's, and the console serves the same ones to its pages under
`/api/m/admin/` (the Admin API card's own are `GET /admin-api` and `PUT`/`DELETE
/admin-api/tunnel`):

| | |
| --- | --- |
| `GET /api-tokens` | the tokens, with `store` (whether the store keeps them), `token_file` (whether `admin.token_file`'s token is accepted too) and `enforced` (whether every request must carry one) |
| `POST /api-tokens` | issue one from `{"name", "note", "expires_at" \| "ttl"}`, answered with `{"token", "id", ...}`; the token is shown this once |
| `PATCH /api-tokens/{id}` | change its expiry from `{"expires_at" \| "ttl"}` |
| `DELETE /api-tokens/{id}` | revoke it |

The `api_tokens` section is the store's, not the config's: `GET /config` never shows it, and a
config exported, imported or synced by a manager carries no token. A fit that has never issued one
behaves as before. The design is [decision 040](decisions/040-api-tokens.md).

## The pages

After logging in, the workbench. Its menu lists the modules the console serves under small section
headings: **Overview** (the **Runtime** page — what fit runs now — and **General config**, the config's own pages),
**Cluster** (when the config sets `admin.cluster`, which makes this fit a manager of other fits), **Feature config**
(the listeners and the hosts first, then every protocol and feature module, and last of all WebDav, BitTorrent and
sync) and **Administration** (the assistant's pages and the account pages). General config holds the config's members
first, then **JSON**, **Consistency** and **Config history**, then **Import / Export**, **Other** and **Logs**. A
role's own pages are no entries of their own: a role running under a feature
config — the tunnel's hub, node and proxy under **Tunnel roles**, the LLM's under **LLM roles** — hangs under that
module, below its own pages, and the module's **Overview** lists it with whether it is on and the page that edits it.
Each feature config opens with an **Overview** of what it has configured now: one row for each listener, host, route,
upstream, service, certificate, zone, channel, policy, library, role, share or pipeline, with its state (on, off or not
configured) and the page that edits it; the Runtime **Overview** lists every one of them in one table at the top, above
the blocks that detail them. A module's
pages open under it, hanging from a guide rail under its icon, and a port's features from one under the
port, so each level reads at a glance; a module with one page is a link. A module's pages and a port's
features start collapsed and open only when the person clicks their head; what is open is kept in the
browser, so a reload shows it again. The **Listeners** entry opens with its **Overview** — the page that lists the
same ports once, with their features, type, bound address and notes, above the form that edits the listeners — then
the engine's ports (HTTP :80 before HTTPS :443, as the ports are written) and, last, **Other listeners**. A port's
**Port config** opens that port alone: its row and its own listener form (or, for a port made by HTTPS by
default, where that is set), while **All listeners** brings the whole list back. A port's features link to the
port's own part of their page, so one click marks one row and the page shows that port's content: the routes that
serve it, its own TLS, its part of Automatic HTTPS. Each port's row has
its type, configured or auto-generated, and its state, on or off: a listener's switch keeps its
settings and closes its port (§ its `disabled` field), and an auto-generated port is managed on the
Automatic HTTPS page. The bar above the table counts the ports on and off.
The **Listeners** entry is the running listeners seen from their ports — the listeners, the ports they bind and the
features they serve are one view: each port opens to the features it serves — its handlers, reverse and forward proxy routes, cache, streaming and WebRTC handlers, layer 4
services, SOCKS, and TLS/ACME/HTTPS by default — each a link to the page that edits it, with the tags
that port carries (PROXY protocol, HTTP/3, on-demand and client certificates) on its line. The roles'
listeners — the tunnel's hub and proxy, the LLM roles' mesh, console and API, streaming, WebRTC and
BitTorrent — are under **Other listeners**, each linking to the page that edits it, at that
listener's own part: choosing one marks that row alone and the page shows that role's form, with the
listener's address, and **All** shows the whole member. The menu can
be filtered (**Ctrl+K**, **⌘K** or **/** from any page; **Enter** opens the first match, **Esc**
clears it), folded to icons, and its modules opened and closed; the theme (Light, Dark, Ocean, Sunset
and Graphite, or the system's) and the language (English or Chinese) are picked at the top right. Each
page has its own URL, `#/<module>/<page>`. Every file input is also a drop zone: files dragged onto it
(media uploads, a `.torrent`, a config to import) are taken as if picked, those of other types left out
with a note, and the media library's uploads start as soon as they are dropped; `.md` skills dropped on
the Skills page are imported, and a `.json` dropped on the JSON editor is loaded into it.

*(Redesigned 2026-12.)* The pages as they were before, with their earlier themes, are kept at
`/legacy/` (**Legacy UI** at the foot of the menu), deprecated: they use the same API, get no new
features, and are removed in a later release.

- **Runtime**: what fit runs now, as blocks in the menu's order: one block for the
  listeners — each port once, with its type (configured, or made by HTTPS by default), its address and
  the one the kernel bound, protocols and tags, the features it serves, and its notes (ACME, plain HTTP,
  redirects) — then the hosts (the engine's and the config's `hosts` member), the config's sources and
  versions, the configured things in one table (every feature config's items, each with its state and the page that
  edits it), one block for every configured feature module of the Feature config section (reverse and forward
  proxy, layer 4, TLS and certificates, cache, streaming, media auth, the media library, WebRTC, the
  tunnel's and LLM's roles, WebDAV, BitTorrent and sync), a module left out of the config having no
  block, and an **Assistant** block at the end: whether it is on,
  where its settings come from, its providers and default model, the switch, and the way to its
  Settings page (hidden in a build without the assistant).
- **General config**: the config's own pages, in the menu's order, then the pages about the config. First its
  members: the log, access log, telemetry, metrics, profiling, limits, engine and the config's sources (Profiling
  turns `pprof` on and off at once, and the Admin API, not the console, then serves the profiles at
  `/debug/pprof/`), each with its form. Then **JSON**: the whole config, editable as text, and the effective config
  with where each part came from. Then **Consistency**: what fit runs compared with the config it runs from, its
  drift and the fixes. Then **Config history**: the versions applied (`admin.history` of them), each as
  v<number>-<the start of its hash>, where each came from, its text, and a button to roll back to it. Then
  **Import / Export** (the whole config to a file and back), **Other** (the members of the schema no page of its own
  edits) and **Logs** (below). The JSON, Consistency, Config history and Logs pages belong to modules of their own:
  they are reached from this menu, and keep their own URLs.
- **Host**: every host name fit serves or is configured with, once, with its type: the engine's (the
  routes' match hosts, the listeners' ACME names, HTTPS by default and the layer 4 services' server
  names) and the config's (`hosts`, with its listeners and note), its listeners and sources joined.
  The configured hosts are added, edited and deleted as any list of the config's is.
- **Logs**: the files fit's own log and the access log write, what each rotates and keeps, the files
  on disk with their sizes and ages, **Rotate now** and **Clean up now** (the second previewing what
  it removes), and the forms of `log` and `access_log`, `time_zone` and `rotate` among them; Save and
  apply is the same bar as any page's.
- **HTTP**, **TCP/UDP**, **TLS**: the protocol pages, each with a small tag in the menu: the reverse
  proxy's routes and upstreams and the cache (HTTP), the forward proxy's routes (HTTP CONNECT), the
  layer 4 services (TCP and UDP), and TLS's certificates, HTTPS by default and ACME. The cache page's
  **General** edits the `cache` member — the default `max_size` of every zone, the `default_ttl` of a response that
  names none, and whether a full zone evicts the least recently used responses (`lru`, on by default) — and its zones
  page edits the routes with the `cache` middleware. The certificates page starts with an overview — how many
  certificates are served, how many from files are configured (enabled and disabled), how many expire within 14 days,
  and how many problems there are (expired certificates, or files that do not load) — and says when the draft differs
  from what runs. **Served now** lists what the running config serves, each with its listener, names, source (the
  config's certificate every TLS listener serves, a listener's own file, ACME or on-demand TLS), issuer, validity and
  days left, and a **Details** dialog with the subject, serial, key type, chain and SHA-256 fingerprint; it can be
  filtered to the certificates expiring or expired. Below it, **Configured certificates** are grouped by who serves
  them — all TLS listeners, then each listener — in the order a client tries them, each row with its certificate and
  key files, the names, expiry, key type and chain read from the files, its on/off switch and whether it serves now.
  **Add** and **Edit** choose a listener (all TLS listeners or one, so an edit can move a certificate), **Check the
  files** reads them on the fit host before Save and apply and says what they hold or why they do not load, and the
  same files may not be added twice to one list; **↑** and **↓** reorder, **Delete** asks first, and a certificate
  turned off keeps its files and settings and is not served. Every change is a change to the draft, and the save bar
  applies it. Each listener's other TLS settings are below; the certificates Automatic HTTPS obtains with ACME are
  managed on the Automatic HTTPS and ACME pages. The ACME page starts with the certificate authority — Let's Encrypt
  (the default, whose directory is left out), ZeroSSL, or a custom directory URL typed in `acme.directory`, which
  stays editable (Let's Encrypt's staging CA is one when trying a change) — and writes the choice into it; ZeroSSL also sets
  `acme.external_account_binding`, the key identifier and HMAC key generated in its dashboard's Developer section,
  which its registration requires. The rest of the page edits the `acme` member itself, each field described in
  place, and its Ask AI asks the assistant which CA to use, as the `tls-acme` skill knows.
- **Streaming**, **Media auth**, **WebRTC**, **Tunnel roles**, **LLM roles**: the config's `streaming`,
  `media_auth`, `webrtc`, `tunnel` and `llm` members, each on a page of its own instead of under Global,
  with a tag naming what it is; the tunnel and LLM pages say their roles start when the config applies.
  Each such page starts with its roles' state bar: a role is **On**, **Off** or **Not configured**, and
  its switch keeps the role's settings in the config while stopping or starting it; a stopped role's own
  pages leave the menu until it is on again, its pages still hanging under the module while it runs, and
  the module's Overview keeps listing the stopped role, off, with the way to its settings.
- **Common settings first** (I246): a form of an object with many fields shows its common ones
  (tagged `fit:"common"`, schema keyword `x-fit-common`), its required ones and those the config
  sets, and folds the rest under **More settings**, closed until opened. A field with a problem or
  that the assistant changed is shown too, and a problem's link opens the fold; a field set or
  cleared while editing stays where it was until the config is read again.
- **A module's routes are edited in its module** (I245): a module whose handlers are set on routes
  has a page that edits those routes in place, as the routes page does, with a tab per handler,
  **Add route** making one of the tab's handler, and the raw tabs holding every route: **Streaming
  routes** (`hls`, `httpflv`, `stream_whip`, `stream_whep`), **WebRTC routes** (`whip`, `whep`,
  `webrtc_proxy`), **Token routes** under Media auth (`media_tokens`), **Library routes** under Media
  library (`vod`, `media_pages`), **Ingest routes** under Sync (`sync_ingest`), **Routes** under
  BitTorrent (`bt_stream`, `bt_publish`), and the WebDAV page's **Share settings** (`webdav`; a
  share's **Edit** opens its form). A save's problems at such a route link to its module's page, and
  the routes page still shows every route but the forward proxy's.
- **Media library** (tagged VOD / channels), beside Streaming and Media auth: the
  [media library](media-library.md) track's pages. **Libraries** lists each library's items from the
  Admin API, searched, filtered by codec, resolution and problems, and paged, with the scan's state and
  a **Rescan** that shows its progress; an item's page has its renditions and their tracks, codecs,
  audio files, subtitles, poster and sidecar, the error a file failed to probe with, and a **Preview**:
  hls.js plays the item through a URL the workbench signs for the user signed in
  (`POST /media/preview`, subject `workbench:<user>`, good for two minutes; a public route plays
  unsigned, a policy without `url_signing` gets a short-lived token), and stops, saying why, at the
  first refusal — an ended session or a rotated key stops it at once. **Channels** edits each channel
  of `streaming.channels` as a timeline: the playlist, items dragged in from the library or added with
  +, reordered by dragging; the schedule, its slots on a day in the channel's time zone (an item
  dropped on the day starts there) and in a list; loop, shuffle, the time zone and the rendition —
  edits of the draft that **Save and apply** applies from the channel's next item on; with what plays
  now and next and its position, **Start**, **Stop**, **Skip** and **Play now**, a preview, and every
  push target's state, last error, bytes, bit rate and actions. **Playback URLs** is a policy's
  `url_signing`: a test URL issued as `media_tokens`' `/urls` issues one (through one of its routes,
  whose `url_prefixes`, `max_ttl` and `url_base` apply, or the policy's bounds), shown and played and
  never kept; the keys by name, where each is kept and its age, never a secret, each rotated (or all)
  after a confirm, its file rewritten as the `media_tokens` revoke does — a key kept inline in the
  config is rotated by editing it; the refusals by reason; and the playback sessions, paged and
  filtered by subject, each with its subject's count against `max_sessions`, each endable after a
  confirm. **Metrics** counts, every two seconds, each library's items, file pool and sample tables
  (bytes and hit rate), each `vod` handler's viewers, requests and bytes a second and segment cache,
  each policy's sessions and 403s by reason, and each channel's state, players and push targets
  (`GET /media/stats`, beside fit's `/metrics`). The config pages are **Library config**
  (`media_library`), **Library routes** (the routes whose handler is `vod` or `media_pages`; the raw
  tabs hold every route), **Channels config** (`streaming.channels` and `streaming.push`; the raw tabs hold
  `streaming`) and **URL signing** (each policy's `url_signing`; the raw tabs hold `media_auth`); a
  save's problems at those members link here, whichever page saved. The preview needs the route's
  `cors` (the page says so when it is missing), as the console's origin is not the listener's; the
  console's Content-Security-Policy lets its pages reach the listeners that serve `vod` and `hls`
  routes, and nothing else. hls.js (1.5.20, Apache-2.0) is vendored in the workbench and loaded only
  when a player first needs it.
- **BitTorrent** (tagged client / tracker), after Sync: the [BitTorrent](bittorrent.md#the-pages)
  roles' pages (I204). **Torrents**, filtered and acted on in bulk, with **Add torrent** (a magnet
  link, a .torrent file or its URL), the alternative rates in the top bar and the client's recent
  events; a torrent's overview, files with their priorities, peers and trackers, its category,
  queue position, sequential download and limits edited in place; **Tracker**, its totals, swarms
  and a user's passkey; **Publishing**, the entries' torrents with their .torrent files and magnet
  links; and **BitTorrent config**. They read the client's events on the console's own route,
  `GET /api/m/admin/bittorrent/events`, a stream the console writes on its connection, and poll
  for the rates.
- **Account**: the signed-in user's password, and the console users' (below); **API tokens**, the
  Admin API's own tokens and its encrypted tunnel (above); **This node**, who
  this fit is, as `GET /api/node` says: its node ID (copied with a click), where the ID is kept, the
  host, fit's, fib's and Go's versions (a release tag as it is; a build from a checkout as its Go
  pseudo-version, `v0.0.0-<time>-<hash>`), the start and uptime, the running config's version
  (`v<number>-<hash>`), ETag and source, the roles running, the schema's digest and the capabilities a
  manager checks.
- **Tunnel** and **LLM**: a module for each role running, as `tunnel.hub` or `llm.node`, with the
  role's pages; a hub's Listeners page adds one listener per protocol, and a node's or proxy's Hubs
  editor gives each endpoint its links, the connections that carry tunnels over that protocol
  ([the tunnel](tunnel.md#links)); a hub's Tokens page, and the LLM roles' links page, issue and
  revoke the link tokens their peers link with ([the tunnel](tunnel.md#tokens), [the LLM
  feature](llm.md#tokens)), which the Admin API's `/tokens` endpoints and `fit token` manage too.

The **Listeners** entry is that same view in the menu, one submenu per listener port, in the order the
config and HTTPS by default make them: a port opens to its handlers (static, respond, FastCGI, media
tokens, media pages — each linking to the page that edits its routes), its reverse-proxy and
forward-proxy routes, its cache (the cache page, which edits the cached routes too) and other middleware, the
streaming handlers (the streaming page, each handler's filtered routes, its `vod` routes and the
channels its HLS, HTTP-FLV or WHEP routes play), the WebRTC handlers (the WebRTC page and their routes),
its layer 4 services, SOCKS, TLS certificates, ACME, HTTPS by default and
the redirect to it, and finally a link to the listener form. The bound address is shown beside the
written one (and the ports HTTPS by default made when the config writes none), and the port's line
carries its tags: PROXY protocol, HTTP/3, on-demand and client certificates, and VOD when it serves
`vod` routes. The Listeners page lists every listener fit runs once — the engine's ports and the roles' listeners, each with its type — above the form that edits the listeners.
A link to a handler's routes
opens its module's page for them (I245), or the routes page filtered to that handler when no module
has one.

The config's pages are forms made from fit's JSON Schema, embedded in the binary: every object,
list and module typed by its schema, with each field's doc, and a checkbox for each member that may
be left out, so that the form is the tree the config is. A field fit adds is edited with no change to
the console. `admin` is not in the forms. Each config page also has `.conf`, `.yaml` and `.json`
tabs that edit the members that page is about as raw text, in that format: the text is read from the
draft, adapted to fit's JSON as it changes (and marked when it does not parse, which stops a save),
and **Save and apply** sends it, with `If-Match`, for the server to merge those members into the
config and apply it through the one path — so it is checked as `fit validate` and the apply check it,
and a text that fails is answered with its path, line and column and applies nothing.

Every page edits the same draft of the config: **Save and apply** sends it whole, with `If-Match`,
or, from a raw tab, sends that page's text, which is merged into the config first. The result says
which version it was applied as, with any warnings. A config with errors is refused and its errors
are shown at their paths. **Check**, beside it, sends the same request with `?dry_run=1`: the server
loads and compiles the draft, tries its new listeners' addresses, and answers as the save would,
without applying anything; its errors are shown where a save's are, and a draft that passes is
shown with the listeners it would add or remove and its warnings, still unsaved. When the config was changed elsewhere since the page read it (`412`), the
page says so: discard the changes to read it again, or copy them from the JSON page first.

For scripts, the console's own endpoints are `POST /api/login` (a JSON body
`{"username", "password"}`, answered with `{"user", "csrf"}` and the session's cookie; a program
keeps the cookie and sends `csrf` in `X-Fit-Csrf` on every request but a GET or a HEAD), `POST /api/logout`,
`GET /api/session` (the same `{"user", "csrf"}`), `GET /api/workbench` (`{"user", "modules",
"built", "assistant"}`: the user, the IDs of the modules served, the roles this binary was built
with, as `llm.hub`, `sync` or `streaming`, and `assistant`: its `{"enabled", "level"}` for this
user, `null` when the fit has none; the workbench hides the pages of a feature built without, so a fit
made with `fit build -without github.com/lesismal/fit/app/standard` shows no LLM, tunnel, WebRTC or
streaming page, and a role console sends `null`, which hides nothing) and `GET /api/node` (the Admin API's `GET /node`, also at `/api/m/admin/node`). Each
module's endpoints are under `/api/m/<module>/`: the config's module, `admin`, serves
`GET /api/m/admin/schema`, the Admin API's endpoints under `/api/m/admin/`, behind a session instead
of the token, as `GET /api/m/admin/config`, and the pages' own: `GET /api/m/admin/users` (the
signed-in user, the users, and whether a store keeps them), `POST /api/m/admin/account/password`
(one's own password, with the current one), `POST /api/m/admin/users/password` (another user's), the API tokens' `GET`, `POST`, `PATCH` and
`DELETE` on `/api/m/admin/api-tokens[/{id}]` and the Admin API card's `GET /api/m/admin/admin-api`
and `PUT`/`DELETE /api/m/admin/admin-api/tunnel` (above), and the raw editors'
`POST /api/m/admin/config/render?format=`, `POST /api/m/admin/config/parse?format=`
and `PUT /api/m/admin/config/text?format=&members=`. A role's module serves its pages' API, as
`POST /api/m/llm.hub/rpc/hub/nodes`.

## Checking the running config

A running fit knows what it actually runs; the config it runs from says what it should. The two can
differ, and the console's **Consistency** page and `fit check` list where, so that each can be settled
deliberately: every difference says whether it is **drift**, which a config change settles, or
**info**, a runtime fact that is not a disagreement.

What is compared: the runtime — the listeners bound, the roles running, the certificates served, the
cache zones, the engine limits in force and the provider parts — with the effective config, the base
config with providers merged in. The differences found:

| | |
| --- | --- |
| Settings that take effect at start | `log`, `access_log`, `telemetry`, `engine`, `acme` and `providers` changed since fit started: the config says one thing and the running service uses what it started with. The fix writes the in-force value back into the config (or keeps the config for the next restart). `limits.max_conns`, `max_pending_bytes` and `max_write_queue_bytes` are the same, read from the running engine. `admin` is info only: it comes from the bootstrap file. |
| Roles | A role the config sets that is not running (it failed to start), and one running that the config no longer sets: remove it from the config, or apply the config again to retry or stop it. |
| Provider parts | Elements a provider (`docker`, `consul`, `consul_kv`, `etcd`, `kubernetes`) added to the effective config but not to the base config: add them to the config (`listeners`, `routes`, `upstreams`, `services`), or leave them provider-owned. Shadowed provider elements are info. |
| Listeners | A config listener with nothing bound, or a bound listener the config no longer has, is drift; a listener at port `0` whose chosen port can be written back is info. |
| TLS | A `tls.acme` name no certificate served by its listener covers is drift (remove the name, or keep it and wait for ACME); a name HTTPS by default added, or a certificate obtained on demand, is info. |
| Upstreams | A config upstream with no pool, or a pool the config does not have, is drift; an upstream all of whose backends are down is info. |
| Cache | A cache zone the config uses but nothing serves is drift; a zone kept from an earlier config is info. |

The pages show each item with its config and runtime values, its category and kind, and one select of
the fixes offered (`add`, `delete`, `replace` or `reapply`); nothing is applied until the user has
chosen, item by item, and confirmed the whole selection. The selected fixes then go through the one
save path: they are checked, applied as a new config version and written to the store, so a fix that
would not load refuses everything and a config changed in the meantime (`412`) is reported. The
`admin` logger records the applied version.

`fit check` does the same from a terminal, through the Admin API:

```sh
fit check -c /etc/fit/fit.json          # list the differences; exit 1 when there is drift
fit check -c /etc/fit/fit.json -json    # the check as JSON
fit check -c /etc/fit/fit.json -fix     # choose one fix per item, then apply them together
```

The bootstrap file's `admin.address` (and `token_file`) say where the Admin API is. With
`admin.cert_file`, fit check speaks https and verifies the API's certificate: with the
certificate `cert_file` holds when it can read it, as on fit's own host, and the system's CAs, or
with the CAs of `-ca`; for the address's host, or localhost when that is unspecified, or for
`-server-name`. With `admin.client_ca_file`, it presents the certificate of `-cert` and `-key`.

```sh
fit check -c /etc/fit/fit.json -ca /etc/fit/admin-ca.pem -server-name admin.example.com
```

The exit code is `0` when nothing drifted, `1` when drift remains (including after `-fix`), and
`2` for a usage, config-load, connection or decoding error.

For scripts and other pages, the endpoints are `GET /config/check` (the running version, its ETag, the
differences and their counts) and `POST /config/reconcile` (a JSON body of the chosen
`{"fixes": [{"id", "action"}]}` and `If-Match`); on the console they are
`GET /api/m/admin/config/check` and `POST /api/m/admin/config/reconcile`.

## Limits and timeouts

| | |
| --- | --- |
| Connections | `max_conns`, 32; a quarter of them for one client, but for loopback; a quarter kept for logged-in ones, and past them a new one closes the oldest without a login |
| Sessions | `max_sessions`, 64, the oldest ended past it |
| A request's header | 16 KiB, read within 10s |
| A request's body | `admin.max_config_bytes` and 64 KiB, 4 MiB and 64 KiB by default, read within 30s |
| Writing a response | 30s; a role's streams are bounded by each wait for the browser instead, 30s |
| A connection | closed 5s after it opens, whatever it sends, until it sends a request with a valid session (a login that succeeds counts), as the Admin API closes an unauthenticated one; then kept 2m idle, until it logs out or an API request finds its session ended, when it is closed 5s later unless a valid session comes first |
| Password checks at once | 2 |
| Admin API calls and role methods at once | 4 running, 64 waiting, each waiting at most 30s; past them `503` |
| A password change | bcrypt's time on the console's pool, two checks at once, then one store write |
| Failed logins | 5 an address (an IPv6 /64) in 15 minutes, then refused for 15 minutes, one check at a time; a wrong current password in a password change counts too; 4,096 addresses kept |

## The assistant

`admin.assistant` sets up the workbench's assistant (see
[decision 031](decisions/031-assistant.md), [039](decisions/039-assistant-switch.md),
[043](decisions/043-ai-write-access.md) and [044](decisions/044-assistant-admin-exec.md)): the
console serves the module `ai`, and the workbench's menu shows **Assistant**. It needs
`admin.console`; without `admin.assistant` the module is still served, with the assistant off, so
that its Settings page can set it up. `admin.store` keeps the on/off switch (with the settings and
keys) and lets the Settings page turn it on at once, without a restart; without a store the switch
is `admin.assistant.enabled` in the bootstrap file, read when fit starts. Off, it answers no chat,
runs no tool, applies no proposal, its MCP server answers 404, and nothing is sent anywhere.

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

**The switch.** `enabled` is on when `admin.assistant` is set and it is left out, and off when
`admin.assistant` is left out. The Settings page starts with it: off, the assistant is only that
page; on, it answers. With `admin.store` the switch is kept there and takes effect at once, and
turning it on needs a provider with a model; without a store the page cannot keep it and says so.

**Providers.** `kind` is one of `anthropic`, `openai`, `openai_responses`, `gemini`, `azure_openai`
(with `api_version`), `ollama`, `openai_compatible` (any server that speaks Chat Completions, with
`base_url`) and `llm_proxy`, this fit's own [llm.proxy](llm.md), called on its `api` address over
loopback with one of its API keys, its certificate pinned when it has TLS. Each provider has
`connect_timeout` (10s), `first_byte_timeout` (2m), `idle_timeout` (1m), `timeout` (10m) and
`retries` (2, only while none of the answer has been taken).

**The Settings page** starts with the switch, then lists the providers with their keys' state,
edits each in a dialog, and
**Test**s one before it is saved: the provider's model list, then a short call to a model, each with
its time; **Read the provider's list** adds the models it lists. The default model, its parameters,
the limits, what of the logs may be sent and each console user's level are set below. **Save
settings** keeps them in the store, from then on in place of `admin.assistant`'s; without a store
they cannot be saved here, and keys come from `api_key_env`.

**Keys** are written, never read back. A key typed on the page goes to the store with the settings,
encrypted with the rest of it; the page shows only whether a provider has one, where from, and its
last four characters. `api_key_env` names an environment variable instead, read at each call, which
a key in the store overrides. A key is never in an answer, a log line or an error, even when an API
says it back, and is sent only over https or to a loopback host.

The endpoints are `GET /api/m/ai/settings` (the settings in use, where from, whether a store keeps
them, a version, and each provider's key as the page sees it), `PUT /api/m/ai/settings`
(`{"settings", "keys": {"<provider>": "<key>" or "" to remove}, "version"}`; `400` with each error at
its path, `409` without a store, `412` when the version is stale) and
`POST /api/m/ai/providers/test` (`{"provider", "key", "model", "models_only"}`; four at once, past
them `429`; a browser that leaves cancels the test's call) and `POST /api/m/ai/state`
(`{"enabled": true|false, "version"}`: the switch, `409` without a store or when turning it on with
no provider and model, `412` when the version is stale; the change takes effect at once).

### The chat panel

Every page's top bar has the assistant's **Ask AI** button, and the menu has it at its top, unless
the assistant is off or the user's level is `off`; **Ctrl+J** (**⌘J**) opens and closes it from any
page. Off, the menu's entry says so and opens the Settings page; a fit built without the assistant
says how to add it in the config file instead. The chat panel
docks beside the page on a wide screen, the page making room for it (its width is dragged on its left
edge, or widened with its button), and floats over it on a narrow one. A new conversation opens with
what the assistant may do at the user's level and a few questions about the page shown, each sent with
a click. Text selected on a page gets a small **Ask AI** button beside it, which opens the panel with
the selection kept for the message. A message goes to the default model with the page shown as context
(its module, page and title, what the page has selected, and the text selected on it; the chips above
the composer show both, the page's chip turns it off, the selection's × leaves it out), and the answer
streams in: Markdown drawn as it comes, each tool
call a folded row with its arguments and its result, an `ask_user` question a row of buttons whose
choice goes back to the model. Until the answer ends, a status line at its foot shows what the
assistant is doing and for how long (thinking, running a tool, reading its results, writing the
answer, working on the page), from the moment the message is sent, so a slow model never looks as if
it did not answer. **Stop** ends an answer, keeping what it came to; **Retry** answers
the last message again; the head picks a conversation, starts a new one or deletes one.

Below the level `write` the assistant reads, and changes nothing itself: the tools it calls (the
**Functions** page lists them, with the level each needs and whether it is enabled) read the config,
the schema, the versions, the status, the metrics, the upstreams' health, the Consistency check, the
certificates, the cache, the media libraries, channels and playback sessions, the WebDAV shares and
their locks, the BitTorrent torrents, tracker and feeds, the sync pipelines, where the effective
config's parts came from, fit's own log and the access log, check a config as `fit validate` does,
convert nginx or Caddyfile text, and ask the user; at the `write` level they also save changes,
through the write tools below. They run on the console's pool, through the Admin API in
process, each within 30 seconds, but `page_save`, which may wait for the person to confirm the
page's review. Every result is redacted before the model sees it (keys, password hashes,
tokens, private keys, the providers' keys, `data.redact`'s patterns, and the members no tool reads:
`admin.assistant`, `admin.console.users`, `admin.store`, `admin.address` and `admin.token_file`), cut
to `limits.max_tool_result_bytes` with a note saying so, and fenced as data, which the system prompt
tells the model never to take as instructions (signed playback URLs and subjects as [the media
library](#the-media-library) says). `log_tail` needs `data.send_logs` and reads the last
1000 messages fit's log keeps in memory; `access_log_sample` needs `data.send_access_log` and reads
the end of the access log's file. The user's words go to the model as written.

**Limits.** `max_tool_calls` bounds the tools one message's answer may call (past it the calls fail
and the answer ends), `max_turns` the messages of a conversation (past it, start a new one),
`max_concurrent_chats` the answers made at once (past it `429`), `max_tokens_per_day` one user's
tokens a day (past it `429`, or the answer under way ends), `max_tool_result_bytes` a tool's result,
`max_stream_bytes` a model answer, and `max_conversations` the conversations kept per user (one more
removes the oldest). A conversation that outgrows its model's window (the model's `context`, 32768
tokens when left out) has its tools' early results cut, then its early turns summarized by the
model; the summary is kept with the conversation and sent in their place.

**Conversations** are kept per user, with admin.store in its section `assistant.chats.<hash of the
user>`, encrypted with the rest of the store, across restarts, each at most 512 KiB and a user's at
most 8 MiB together; without a store they last until fit restarts. A user sees only their own.

The endpoints are `POST /api/m/ai/chat` (`{"conversation", "message" | "retry": true | "answer":
{"id", "choice"}, "page", "lang"}`; answered as SSE: `data:` events of type `start`, `text`,
`thinking`, `tool_call`, `tool_result`, `ask`, `usage`, `summary`, `proposal`, `confirm` (a write
waiting for the person) and `page_call`, then `event: end` with `{"type": "done", "reason"}`
(`answer`, `ask`, `confirm`, `max_tool_calls`, `max_tokens_per_day`, `stopped`)
or `event: error` with `{"message"}`; `403` for a user whose level is `off`, `404` for a
conversation that is not, `409` without a model, for a conversation answering already or at its
turns, `429` past the chats at once or the day's tokens), `POST /api/m/ai/chat/stop`
(`{"conversation"}`), `GET /api/m/ai/conversations`, `GET` and `DELETE
/api/m/ai/conversations/{id}`, and `GET /api/m/ai/tools` (the user's level, the model, and every
tool with its level, group, schema and whether this user may call it; the write tools are listed
too, at level `write`, and offered only to a user whose level reaches it).

### Proposals, levels and the audit log

**Levels.** `admin.assistant.users` gives each console user a level, `default_level` the others':
`off` (no panel), `read` (the read tools), `edit` (also the open page's drafts, I154), `propose`
(also the propose tools), `apply` (also applies proposals) and `write` (also saves changes and runs
Admin API requests: `config_write`, `proposal_apply`, `admin_exec` and `page_save`, after the person
confirms a change — in the panel for all but `page_save`, in the page's own review for it — unless
their `confirm_writes` is off; a `GET` through `admin_exec` runs at once), each including the ones
before it; `edit` when left out, so the assistant drafts changes and the person saves them.
A tool is offered to the model only when the user's level reaches its own, and every call is
checked again against the settings in use when it runs, so that a level lowered on the Settings
page stops the next call of a chat under way.

**Proposals.** Below `write`, the assistant changes nothing either: with `propose` or `apply` its
propose tools add steps to the conversation's one pending proposal. `config_propose` changes
members, whole
(`members`, `null` removing one) or by operations at JSON pointers (`ops`: `add`, `replace`,
`remove`); `reconcile_propose` picks Consistency fixes by difference and action;
`rollback_propose` applies a kept version again; `cache_purge_propose` purges a zone by URL, by tag
or all. Each step is checked with the others on the running config, as `fit validate` checks it,
and the proposal keeps the ETag and version it was checked on; a step that is wrong in itself is
refused and not added, while one that leaves the whole invalid is kept, with the errors, for the
next step to mend. A proposal's config steps are of one kind: patches, merged and applied as one
`PUT /config/text?members=` of the top-level members they change; reconcile fixes, applied
together as one `POST /config/reconcile`; or one rollback, `POST /rollback/{n}`. Purges go with any
of them and run after the config. No step may touch `admin` (its members are out of every tool's
reach, and it changes only when fit restarts), nor write a secret: a value the model saw as
`[redacted]` may be written back only where the config has it, and is then the config's own again.
At most 32 steps and 256 KiB of arguments. A `config_propose` step may list what it did not carry over
from a config moved from another server (`unconverted`, at most 100 items of 500 bytes), shown with
the proposal.

The panel shows the pending proposal above the composer: its steps, the members it changes, whether
it checks, its diff in `.conf`, `.yaml` and `.json` (redacted), **Review and apply…** and
**Discard**. Apply opens a dialog with the whole diff; only its **Apply** applies, as the user, with
`If-Match` the ETag shown and the revision confirmed: one new version, the console's, saved to the
store and listed in the config history, then the purges. Cancelling the dialog sends nothing. When the
config changed since the proposal was checked, the apply is refused and the proposal is moved to
the new version and offered again, to be reviewed and confirmed anew; a change the Admin API
refuses applies nothing, and the proposal stays with the reason, which the model is told too. Only
a user whose level is `apply` or `write` applies; `propose` users' proposals wait for one, who sees
every user's pending proposals on the **Proposals** page.

**Writes.** A user whose level is `write` has the four write tools, and the assistant saves through
them as that user:

| Tool | Level | What it does |
| --- | --- | --- |
| `config_write` | `write` | a config change like `config_propose`'s, checked as `fit validate` and with the Admin API's dry run, saved as one new version through the one save path, `PUT /config/text` with `If-Match`; it returns the version, its warnings and the diff |
| `proposal_apply` | `write` | the conversation's pending proposal, through the panel's own Apply path: its config change as one version, then its cache purges and its media, BitTorrent and WebDAV steps |
| `page_save` | `write` | the open page's draft, through the page's own Save and apply ([drafts on the page](#drafts-on-the-page)), with the page's review for the person unless their confirmations are off |
| `admin_exec` | `write` | one request to the Admin API, in process, for the operational actions no other tool covers ([executing the Admin API](#executing-the-admin-api)) |

`confirm_writes`, per user, on unless set false and toggled on the Settings page as **Write without
confirmation**, decides whether a write waits for its confirmation. Preparing a `config_write` or
`proposal_apply` saves nothing: it ends the answer with a **confirmation card** above the composer,
with the change's members, its check, its diff in `.conf`, `.yaml` and `.json`, and **Apply** and
**Cancel**. Only the card's Apply sends the write, as the person, with the write's revision and the
config's ETag the card showed, so that what is saved is what was seen. A `config_write` or
`proposal_apply` saves exactly once: a second Apply, a confirm after a Cancel, or one racing another
is refused `409` and changes nothing, and Cancel changes nothing. When the config changed
since the write was checked, the confirm is refused `412`, the write expires, and the model is told
to read the config again and make the change again; `proposal_apply` offers the proposal again, as
the panel's apply does. `page_save` is instead confirmed by the page's own review dialog: its
**Confirm and save** sends the page's Save and apply, and **Back to editing** saves nothing. With
confirmations off, the call saves at once, with no card and no review. None of the tools changes
`admin` or writes a secret, as no proposal does.

**The audit log** keeps what the assistant did: each answer that called tools (its calls, redacted
and cut, the proposal it left and how it ended), each apply, refusal, offer again and discard, each
pending write's confirmation, cancel or expiry, and each `admin_exec` request made, confirmed,
cancelled or failed as kind `exec`, with its method, path, query, member, the status the API
answered and its result, with the user, the time, the conversation, the skill, the tool, the members
a write wrote, the proposal's steps and the version made.
It holds `limits.max_audit_entries` (1000) entries, kept in the store's section `assistant.audit`
across restarts, and is read on the **Audit log** page.

#### Executing the Admin API

A fourth write tool, `admin_exec`, makes one request to the Admin API in process, as a program with
the API's own authority would, for the operational actions no other tool covers: `POST /reload`,
`POST /rollback/{n}`, `POST /config/reconcile`, `POST /cache/purge`, `POST /logs/rotate` and
`/logs/cleanup`, a media library's rescan, a torrent's pause, resume, recheck or removal, a
streaming channel or push target's start, stop or skip, a sync pipeline's pause, resume, snapshot or
dead letters, and the like. It is never the shorter path to a tool's own job: read with the read
tools, save with `config_write`, and propose with the propose tools when the person wants a proposal
to review; `admin_exec` is for an operational action no tool does, or one the person asks to run
now. The call
is in process, so the API's listener and token are not involved, and it reaches the API even when
that listens on loopback only; the console's own API is not the Admin API and is never reached.

| Argument | What it is |
| --- | --- |
| `summary` | what the request does and changes, in one sentence the person reads on the card |
| `method` | `GET`, `POST`, `PUT`, `PATCH` or `DELETE` |
| `path` | the Admin API's path from `/`, as `/reload` or `/rollback/7`; not a URL, and the query is not part of it |
| `query` | the query string without `?`, as `zone=main` or `dry_run=1` |
| `body` | the request's body; a `GET` has none |
| `body_format` | `json` (the default when a body is set, sent as `application/json`) or `text` (`text/plain`) |
| `if_match` | the config's ETag a change is made on, as `config_get` gives it, when the API takes one |
| `member` | on a manager, the member whose Admin API runs the request (below) |

A `GET` changes nothing and runs at once, to read a state no tool reads. Every other method is a
change and goes through the write tools' one path: with `confirm_writes` on, the answer ends with a
**confirmation card** showing the summary, the method, the path, the query, the member and the body
(monospace, folded), with **Apply** and **Cancel**; nothing is sent until Apply, it is sent exactly
once, and the status and result are shown on the card, which the conversation keeps across a
refresh. With confirmations off, it runs at once and no card is shown. An exec names no config ETag
of its own: its request is no config change, so a config that moved on does not expire it, and a
replay or a confirm after a cancel is refused `409` as any write is. The answer is the status the
API answered, the body redacted and cut to `limits.max_tool_result_bytes`, the ETag it sent, and
the member it ran on. A JSON body is redacted as `config_get` redacts it; the members no tool hands
a model (`admin.assistant`, `admin.console.users`, `admin.store`, `admin.address` and
`admin.token_file`) are left out of `/config` and `/config/effective` and of a `GET
/config/<pointer>`'s own subtree, so a pointer that names one of them shows none of it, and one that
names a secret shows none of it either, unless it is the selector a secret keeps — a `rate_limit`'s
`key`: `ip`, `route` or `header:Name` — which `config_get` shows too. Its arguments are bounded as a
write's (256 KiB). A status that is not a 2xx is the call's error: the
model is told the status and the answer, reads the state again with `config_get`, `status_get` or
the versions, says whether anything was made, and makes the request once more on what it read.

Some paths are never called, whatever the method, and the tool says why: `/tokens` and
`/api-tokens` (a token is shown once, to the person who asks for it), `/admin-api` (it can lock the
person out of the API), `/config/import` and `/config/export` (a whole config, its secrets with it)
and `/node/managed` (a manager's record of what it owns in a node's config). The person does those
on the pages that are theirs, and the assistant says which.

On a manager ([the assistant on a manager](cluster.md#the-assistant-on-a-manager)), `member` runs
the request through the manager on that member's Admin API instead: a `GET` needs the role `viewer`
on the member, and any other method the role `admin` on it; a write also only while the manager's
members can be written (its document is not read-only) and the member runs this manager's config
schema. The gate
is stricter than the member's pages: the switcher passes the text conversions, Check and a dry run
without the admin role, while every request `admin_exec` sends that is not a `GET` is a change the
person confirmed and needs the admin role too. The manager records it in its cluster audit log as
`node.api` with the detail `admin_exec: METHOD path: status`, and `, config version N` when the
answer carries the version, with the member's version before and after and the digest of the body,
never the body itself; a request without an answer is `unknown`, and one that cannot be recorded is
refused. The assistant's level on a manager is capped
by the user's roles, so only a cluster-wide admin keeps `write`.

The endpoints are `GET /api/m/ai/proposals` (the pending proposals: the user's, and every user's for
one whose level is `apply` or `write`), `GET /api/m/ai/proposals/{conversation}` (`?user=` for
another's: the
proposal checked on the running config, with `revision`, `etag`, `stale`, `steps` and each step's
error, `changed`, `diff` by format, `valid`, `errors`, `unconverted`, `can_apply`), `POST
/api/m/ai/proposals/{conversation}/apply` (`{"id", "revision", "etag", "media_tag", "user"}`; `200` with
`outcome` `applied` or `partial`, the `version` and the purges; `403` below `apply`; `409` for a
revision not the proposal's or a conversation answering; `412` when stale, with the proposal
offered again; `422` when it does not check or the Admin API refused it), `POST
/api/m/ai/proposals/{conversation}/discard` (`{"id", "user"}`), `POST /api/m/ai/writes/{id}/confirm`
(`{"conversation", "revision", "etag"}`; `200` with the write applied and its `version`, or, for an
`admin_exec` request, the `status_code` the Admin API answered and the write's `result`; `403` below
`write`; `409` for a write already decided, or a revision or ETag not the one the card showed;
`412` when the config changed, the write expired and nothing was saved; `422` when an `admin_exec`
request itself failed, with its status and answer), `POST
/api/m/ai/writes/{id}/cancel` (`{"conversation", "revision"}`; a write cancelling changes nothing)
and `GET /api/m/ai/audit`
(`?user=`, `?conversation=`, `?kind=` `chat`, `apply`, `discard`, `write`, `exec` or `media`,
`?before=` an entry's `seq`, `?limit=` up to 500; the latest first).

### Drafts on the page

A user whose level is `edit` or above has the change they ask for drafted where they are: on a page
that edits the config (the Feature config and General config pages with a form and `.conf`, `.yaml` and
`.json` tabs, and the roles' pages), the assistant writes it into the page's form or text tab as an
unsaved draft, and the person reviews it there and clicks **Save and apply**, which goes through the
page's ordinary apply path and is recorded as that person's change. The assistant never presses it;
a user whose level is `write` may ask it to save the draft with `page_save`, which takes that same
path.

The page tools: `page_get` (level `read`) reads what the page holds now, unsaved edits included: the
members it edits as its draft has them (redacted), the tab shown, a text that does not parse and the
last save's problems. `page_edit` (level `edit`) drafts a change for the members the page edits:
members set whole (`members`, `null` removing one), operations at JSON pointers (`ops`: `add`,
`replace`, `remove`), or the page's part as `text` in one of its tabs (`format` `conf`, `yaml` or
`json`), with a `summary` the page shows. `page_revert` (level `edit`) takes the assistant's drafts
out again, back to what the page held before the first of them; it is refused once the person has
changed the page since, when the page's own **Revert the assistant's draft** (which asks first) or
**Discard** does it. `page_save` (level `write`) saves the draft the page holds, through the page's
own Save and apply: the page lists the changes and asks the person to confirm, unless their
`confirm_writes` is off and it saves at once, and answers the new config version and its warnings,
or the page's errors. It does nothing when no page edits the config, or the page has no unsaved
changes, and it waits for the person's confirmation as long as they take: it is the one page tool
not bound by the 30 seconds.

A page declares what it edits, and the panel sends it with the page as `editable`
(`{"members", "formats", "tab", "unsaved", "assistant_draft"}`); the page tools are offered only
while the page shown declares an editor, and never over MCP, which has no open page. Before the page
gets a draft, fit checks it on the console's pool: every member it sets is one the page edits, none
is in `admin`, no secret field is written (a value the model saw as `[redacted]` may be copied back,
and the page puts back the value it holds there), its text parses in its format, and its arguments
are at most 256 KiB; a draft that fails is refused with why and never reaches the page. A change the
page cannot hold (another member, a secret, `admin`, a role's own settings) is proposed instead, or,
below `propose`, described for the person to make on the page that edits it.

The page then applies the draft to its shared draft as a person's edit is applied, running its own
check of a text (`POST /config/parse`, as for a typed one), marks the fields it changed, a note above
the forms with **Revert the assistant's draft**, and an **Assistant draft** badge beside **Unsaved
changes** in the top bar, and answers with what it changed. No page tool calls `PUT` or `PATCH
/config`, `/config/text`, a reconcile, a rollback or a purge, nor saves: the version, the ETag and
the config history stays as it was until the person saves, and the audit log has the page tools' calls
as tool calls of the chat, never as a change. A save, a discard or a read of the config again ends
the draft's marks.

The page tool's call reaches the panel as the stream's event `page_call` (`{"id", "name",
"arguments"}`, the arguments as fit checked them); the panel runs it on the page shown and answers
`POST /api/m/ai/chat/page` (`{"conversation", "id", "result" | "error"}`; `409` when the
conversation does not wait for that call), whose result is redacted and bounded as any tool's. The
chat waits for the answer at most 30 seconds, and no longer than the browser stays, but
`page_save`, which waits for the person's confirmation in the page's review; ending or stopping the
chat ends that wait, and a late answer is refused `409`.

### Filling a form

On any other page with a form, and in any dialog open over a page (a model, a template, an alert
rule, the settings of a role), a user whose level is `edit` or above has the assistant fill it in
with the page tool `page_fill`: it types into fields, ticks or unticks checkboxes and picks a
select's option, as the person would (the page's own input and change handlers run), marks each
field it set, and says what it filled. It never submits, saves or clicks a button, and never sets a
secret: a password field, or a field whose label or name says password, secret, token or key, is
listed without its value and refused. The person checks the marked fields and saves; the save is
reviewed as every save is (below). `page_revert` puts back what the fields held before the fills.

The panel sends the form with the page as `editable.fields` (`{"field", "type", "label", "value",
"checked", "options", "secret", "disabled"}`, at most 60, values cut to 120 characters;
`editable.form` is `dialog` or `page`): the open dialog's form when one is open, else the page's own
when the page edits no config (a config page's form is drafted with `page_edit`). Fields are named
by ids the page gives them (`data-ai-field`, as `f3`). `page_fill` takes `{"summary", "fields":
[{"field", "value"}]}`, a value a string, a number or a boolean, at most 100 fields and 64 KiB a
value; fit refuses a field the page did not list, a secret field and any other value before the
page gets the call, and the page refuses again a field that is gone, disabled or a password.
`page_get` adds the whole form (`form`: its fields with full values and options). `page_fill` is
offered only while the page shows a form, and `page_edit` only while it edits the config. With a
dialog open, the docked panel stays beside it, so the person talks to the assistant about it.

### Reviewing a save

Every save of what a person edited in the workbench, with the assistant or without it, first lists
what it changes, and sends nothing until the person confirms: **Save and apply** on the config's
pages, importing a config, rolling back to a version, the assistant's Settings, and the Save of each
role's and feature's forms and dialogs (models, profiles, settings, groups, templates, alert rules,
webhooks, roles, limits, feeds, tokens, the password). The dialog **Review the changes before
saving** lists each point: what was added, removed or changed, at its path, with the value before
and after (a secret only as changed, never its value; lists of named things matched by name), and,
for a text, its changed lines. **Back to editing** keeps the edits unsaved; **Confirm and save**
sends the save as before. A change the assistant drafted or filled is marked so.

**Ask AI to review** in the dialog opens the panel beside it on the skill `change-review`, with the
points as the page's selection (values of secrets left out): the assistant reads what it needs and
answers with a summary, each point, the risks, what looks wrong or missing, and whether it looks
safe to save; it never saves. A proposal's Apply has its own confirmation, with the whole diff
([Proposals](#proposals-levels-and-the-audit-log)). Actions that are not saves of an edit (delete,
pause, run, test, kick, purge) keep their own confirmations.

The workbench's pages use `UI.review(o)` (a Promise of whether to save), `UI.reviewed(o, save)` and
`UI.changes(before, after)` from `core/ui.js` for it.

### Skills

A skill is a named task: when to use it, a prompt that says how, the tools it may call, the inputs it
takes and, if it wants one, its model. It is written as Markdown, YAML front matter between two lines
`---`, then the prompt:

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

`name` (lower case letters, digits and `-`, at most 40), `title` and `description` are needed;
`title_zh` and `description_zh` are what the workbench shows in Chinese; `tools` names the tools it
may call, and is narrowed again by the user's level and the settings (`ask_user` is always there);
`model` is `provider/model` of a provider the settings have, or a model of the default provider;
`inputs` (at most 8) and `examples` (at most 8) are shown on the Skills page and in the panel. A
skill is at most 32 KiB. Front matter that is not this — a key not listed, a value of the wrong
kind, a name taken, YAML that does not parse — is refused with the line it is about.

fit has thirty-three built-in skills, embedded in the binary: `explain`, `route-builder`,
`reverse-proxy`, `tls-acme`, `rate-limit-auth`, `cache-tuning`, `diagnose`, `drift-explain`,
`log-analysis`, `security-review`, `migrate`, `media-setup`, `llm-mesh-setup`, `tunnel-setup`, the
media library's `vod-setup`, `channel-scheduler`, `library-health` and `playback-troubleshoot`
([below](#the-media-library)), the cluster's `fleet-health`, `rollout-planner` and `cluster-drift`
([below](#across-a-cluster)), the sync role's `sync-pipeline` ([below](#sync)), `bittorrent-setup`
and `torrent-troubleshoot` ([below](#bittorrent)), `webdav-setup` ([below](#webdav)), `l4-proxy`,
`forward-proxy`, `access-lists` and `service-discovery`, `admin-api-access`, `change-review`, which
the review dialog's
**Ask AI** runs on the changes a page is about to save, `save-config`, which makes the config
change asked for, checks it and saves it as one new version, reporting the version and warnings and
fixing what does not check, and `admin-ops`, which runs the operational Admin API requests no tool
covers — a reload, a rollback, a reconcile, a purge, a log rotation or cleanup, or a media, torrent
or sync operation — after reading first, and reports the status, the version and the warnings.
The **Skills** page lists them with those users added: each one's title and what it is for, the
tools it names (those the user may not call struck through), and whether it is enabled; a skill is
viewed whole, exported as its `.md`, and run from one of its examples with **Try**. A user whose
level is `apply` or `write` adds skills (from a template, or by importing `.md` files), edits and
deletes those
added, and enables or disables any; a built-in skill is not changed or deleted, but exported,
renamed and added as one's own, and the built-in one disabled. Skills added are shared by every
console user, at most 64, kept in the store's section `assistant.skills` with which built-in ones
are disabled; without a store they last until fit restarts.

In the panel, **Skills** picks one, and typing `/` at the start of a message lists the enabled
skills that match; `/name the rest` runs the skill on the rest. The chip above the composer says
which skill the conversation runs, and its × stops it. Without a skill, each call's system prompt
lists the enabled skills, each by name and its one-line English description, and the model loads
one with `skill_load` when the person's request fits it: the tool's result is the skill's whole
prompt, and from then on the conversation runs that skill. While a skill runs, the system prompt
carries its prompt and no catalog, and the model is offered the tools the skill names that the
user's level and the settings allow, and `ask_user`; a tool it names above the level is not
offered, and the prompt says so. The catalog takes at most a tenth of the model's window: past
that, the skills are listed by name only. The audit log names the skill each answer ran.

The endpoints are `GET /api/m/ai/skills` (every skill, without its prompt, each with `builtin`,
`enabled` and `tool_state`, and whether this user may change them), `POST /api/m/ai/skills`
(`{"source"}`: added; `400` with `{"error", "line"}`, `409` for a name taken or past 64),
`GET /api/m/ai/skills/{name}` (whole, with `prompt` and `source`), `PUT` (an added skill replaced,
its name may change), `DELETE`, and `POST /api/m/ai/skills/{name}/enable` and `.../disable`; a
change needs the level `apply` or `write` (`403` below `apply`). `POST /api/m/ai/chat` takes
`"skill"` with a
message (a name, or `""` to stop the conversation's) and `"inputs"` (the skill's inputs, at most
2 KiB each, sent to the model as data); a message `/name ...` of an enabled skill is the same as
`"skill": "name"`. Its `start` event carries the `skill` the chat runs, and an event `skill` says
that `skill_load` set one.

### Ask AI on the pages

Where the work is, a page has an **Ask AI** button. A click opens the panel on a new conversation
with a skill picked, its inputs filled in, the thing asked about given to the page as its selection
(sent with the page as context, as `WB.select` does), and a question in the user's language, which is
sent at once: the first answer is about that thing. The question shows in the conversation as the
user's message, as if typed.

| Where | Skill | Inputs | What goes as the selection |
| --- | --- | --- | --- |
| A save's problems, a failed save, a `.conf`/`.yaml`/`.json` tab whose text does not parse | `explain` | `error`: the error and each problem with its path, line and column; `path`: the member, when the problems name one | the problems; the text they are about, the lines around each problem's line, numbered, or, for a save of the forms, the draft's values at the problems' paths |
| Each field of a form (the button beside its name) | `explain` | `path`: its schema path (`routes.handler`, indexes and keys left out) | the field's path in the draft (`routes[0].handler`), its type and its value |
| Each difference on the **Consistency** page | `drift-explain` | `difference`: its ID | its name, kind, category, detail and the fixes offered (not its values: the skill reads them) |
| Each port of the **Listeners** entry, and each of its entries that lists routes | `diagnose` | `route`: the names of the port's or the entry's routes | the port (name, address, the address bound, protocols, tags), its entries, and its routes' match, handler, upstream and middleware |
| Each route of **Reverse proxy → Routes** | `diagnose` | `route`: its name | its match, handler, upstream, listeners and middleware |
| An upstream with backends down, on the **Overview** and **Reverse proxy → Upstreams** | `diagnose` | `route`: the routes that proxy to it | its backends: address, up, probed down, in flight, succeeded, failed |
| A spike on the **Overview**: an error counter that rose between two refreshes (requests failed on an upstream, connections refused, reloads failed), listed for a minute | `diagnose` | `route`, for an upstream's | the counter, by how much it rose and in how many seconds, its total, and the upstream's backends |
| An item's probe error on its **Media library** page | `library-health` | `library`, `item` | the library, the item, the file and its error |
| A push target in error on the **Channels** page | `channel-scheduler` | `channel`: the target's channel, when it is a channel's | the target: name, stream, channel, protocol, server (never its stream key), state, error, connects and failures |
| A policy's URLs refused 403, on **Playback URLs** and **Metrics** | `playback-troubleshoot` | `policy`, `status`: `403` | the policy and its refusals by reason |
| A manager's **Cluster → Overview**: the fleet (the members shown), and each member's card | `fleet-health` | `group`, the one filtered by; or `member` | the members' states in short: status, error, versions, drift, nearest certificate, backends down |
| A failed batch of a rollout, on its page | `rollout-planner` | `rollout`, `batch`, its `group` or `template` | the rollout's kind, state, reason and strategy, and the batch's members with their gates and errors |
| A drifting member on **Cluster → Drift and alerts** | `cluster-drift` | `member` | its sync with its templates and its consistency check's counts |
| The LLM roles' link map, and the tunnel's map and paths | `diagnose` | — | the box or line selected, and the map as drawn: boxes with their facts, lines with latency, calls, errors and rates (the tunnel's diagram is closed, so the panel shows) |
| A failing listener on **Tunnel roles → hub → Listeners**, or an uplink in error on a node's or proxy's **Hubs** page | `tunnel-setup` | — | the listener (protocol, address, path, error) or the uplink (name, state, error) |
| A share's counters, on the **WebDAV** page | `webdav-setup` | — | the share: its root, where its locks are kept, the locks held against their bound, its requests by method, bytes, failed uploads and 503s |
| A lock, on the **WebDAV** page | `webdav-setup` | `path`: the path it locks | the lock: root, path, depth, scope, the user and owner, and its expiry |
| A torrent's row and page, on **BitTorrent → Torrents** and a torrent's page | `torrent-troubleshoot` | `torrent`: its name or ID | its state, why the role holds it, its error, progress, rates, peers and category |
| The tracker's refusals, on **BitTorrent → Tracker** | `torrent-troubleshoot` | — | the refusals by reason, the torrents and peers tracked, whether it is private and its allow-list |
| A feed's error, on **BitTorrent → RSS** | `torrent-troubleshoot` | `error`: the error it shows | the feed's result, error, interval, and the items it has seen and added |
| A proposal whose apply failed, or that does not check, on its card in the panel or on the **Proposals** page | `explain` | `error`: the failure, or each problem at its path | the proposal: its steps, the members it changes, its revision and base version, whether it is stale and its errors |
| A failed, refused or expired entry on the **Audit log** page | `explain` | `error`: the entry's outcome and detail | the entry: its kind, user, conversation, outcome, detail, tool and members, and the version |

The buttons show only where the panel does: the console serves the module `ai` and the user's level
is not `off`. Without the module no button is made, nor for a user whose level is `off`, and until
the panel has read the level they are kept hidden. A skill that is disabled is left out — the
question goes without it, and the conversation
says so; while an answer runs, a click is refused with a note. Secrets stay out: a field whose path
names a secret goes without its value, the text's lines that set a secret go with `[redacted]`, and
the selection is bounded (strings cut at 1,500 characters, lists at 40 items, the whole at 8 KiB)
before the server redacts it and cuts it to 16 KiB as all page context. An input is at most 2 KiB.

### The media library

The media library's tools (I152) read the libraries, the `vod` routes, the channels and the
`media_auth` policies of the [media library](media-library.md) through the Admin API in process, as
the **Media library** pages do, and are offered as the other tools are, by level:

| Tool | Level | What it does |
| --- | --- | --- |
| `media_library_search` | `read` | the libraries with their scans, errors and file pools; or a library's catalog problems and a page of its items (25, at most 100), searched (`q`) and filtered (`codec`, `errors`, `min_height`, `max_height`) |
| `media_item_get` | `read` | an item whole (files, tracks, codecs, renditions, audio, subtitles, poster, sidecar, probe errors), what uses it now (`GET /media/library/{name}/usage`), and, with `sidecar`, its sidecar or a draft of one |
| `channels_status` | `read` | each channel's state, error, now and next with the position, counters and push targets (state, bytes, bitrate, last error; a target's URL as scheme, host and app only), and streaming's own push targets |
| `playback_sessions` | `read` | each policy's `url_signing` settings, keys by name (and which rotate), sessions playing and URLs refused by reason, the resources played most, the `vod` caches and the libraries' pools; for a policy (the only one that signs when none is named), a page of its sessions (50, at most 200) by subject and start, narrowed by `resource` or `subject`, and each subject's sessions playing set against `max_sessions` |
| `media_scan_propose` | `propose` | a rescan of a library |
| `media_session_end_propose` | `propose` | playback sessions of a policy ended, each by its subject as shown and its ID (at most 100) |
| `media_key_rotate_propose` | `propose` | a policy's key rotated (one of the keyring by name, all, or the single secret): only a key kept in a `secret_file` |
| `media_file_propose` | `propose` | an item's files renamed, moved or deleted, or its sidecar written, one step per item |

**What reaches the model.** No tool hands it a key, a signature or a playback URL: the Admin API's
media answers carry none, a push target's `url` in the config is redacted whole (it holds the stream
key), and the redaction replaces any URL or path whose query carries `sig=` with `[redacted playback
URL]`, and a `sig=` or `fit_media_grant=` left alone with `[redacted]`, wherever it appears (an
error, a log line, the page's context). A test URL is issued only by the **Playback URLs** page,
never by a tool. A session's subject goes as `subject-` and 16 hex digits of an HMAC of it under a
key fit makes each time it starts, the same for one subject while fit runs, unless `admin.assistant.data.send_subjects`
is set (the Settings page's **Send playback sessions' subjects as they are**); the propose tools take
a subject back in either form. Addresses and session IDs are sent as they are.

**Media steps.** The propose tools add steps to the conversation's one pending proposal, as the
config's do. They are actions, not config: they go with a config change of any kind, as cache
purges do, and are applied after it, in the order proposed, then the purges; each through the Admin
API's media endpoint, as the person who applies the proposal (`Fit-Console-User`), so that a change
of files is written to the audit log as a `media` entry of theirs, beside the apply's. Each step is
checked on what runs now: the library, item, policy, key and sessions exist, a key rotates only from
a file, a sidecar is one the library reads, one file step per item, and sessions that no longer play
are left out with a note. A file step reads what uses the item (`GET /media/library/{name}/usage`):
the channels whose list or schedule names it, those playing it now or next, and the viewers playing
it; the step's result tells the model, and the proposal's card and the confirm dialog show it, with
what the change does to them (a delete of a file a channel plays names that channel). The view
carries `media` (each step with its usage, warning, sessions and a sidecar's diff) and `media_tag`,
a digest of what it shows of each item (in use or not, the channels that name or play it, whether
viewers play it); the apply sends it back, and one that does not match what uses the items now is
refused `412` and the proposal offered again with the new warnings. The steps a person
confirmed are then sent with `force` for an item in use, which the person saw; one that came into
use meanwhile is refused by the library and is that step's error. A step that fails leaves the
others applied, and the outcome `partial`, with each step's result (`media` in the answer).

**MCP.** The media tools are served on `/mcp` as the others are: the read ones to a token whose
level is `read`, and the propose ones to a token whose level is `propose`; their proposals are
applied in the workbench only.

**Skills.** `vod-setup` sets up a library, its `vod` routes and `url_signing` from a description of
the site; `channel-scheduler` writes a channel's list or schedule from items described in words, and
its push targets, and finds why a push target fails; `library-health` finds probe errors, missing
renditions or subtitles and codecs players cannot play, and gives the ffmpeg steps that prepare the
files; `playback-troubleshoot` finds why viewers are refused or stall from the 403s by reason, the
session caps, the grants, the caches and the file pool, and may propose ending sessions. The media
pages' **Ask AI** buttons run them (the table above).

### Sync

The **Sync** menu (I190) holds the sync role's pipelines: **Pipelines**, each one's state,
throughput and lag as sparklines of the page's polls, records read and acknowledged, errors and the
last one, its queue and the dead letters it keeps (and the draft's pipelines that do not run yet), and
**New pipeline**; a pipeline's **Overview** with Pause, Resume, New snapshot, Test connection and Dry
run, its counters, sinks and job, **Edit** (its form made from the schema, in the shared draft, whose
Test connection and Dry run check the draft before Save and apply), **Checkpoint** (set or reset)
and **Dead letters** (replayed or dropped); and **Sync config** for the whole `sync` member. Each
change that skips, replays or loses records asks first.

The assistant reads them with four read tools, which change no pipeline: pausing, resuming, a
snapshot, the checkpoint and dead letters stay the person's, on the pages.

| Tool | Level | What it does |
| --- | --- | --- |
| `sync_pipelines` | `read` | every pipeline's state, last error, counts, throughput, lag and dead letters kept; or one pipeline's whole status with its config as it runs |
| `sync_test` | `read` | a running pipeline's source and sink connections tested, writing no record |
| `sync_dry_run` | `read` | a running pipeline's first records (5, at most 20) through its transforms, from its checkpoint or its start, writing nothing |
| `sync_dead_letters` | `read` | a pipeline's dead letters (20, at most 100, after an ID): error, where it failed, attempts and record |

The records of a dry run and of dead letters are the person's data: each value of their key and rows
reaches the model as its kind only (`(string)`, `(int)`, a map's fields by name) unless
`admin.assistant.data.send_records` is set (the Settings page's **Send the records of sync dry runs
and dead letters as they are**); namespaces, operations, positions and errors always go. On a
manager, `sync_pipelines` and `sync_dead_letters` take `member`. The skill `sync-pipeline` builds a
pipeline from a sentence and finds why one stalls, lags, stops or keeps dead letters; a pipeline's
last error and its dead letters have Ask AI buttons that run it.

### BitTorrent

The [BitTorrent pages](bittorrent.md#the-pages) (I204) have four read tools and three propose
tools, which read the `bittorrent.client` and `bittorrent.tracker` roles through the Admin API and
add steps to the conversation's proposal, as the media tools do:

| Tool | Level | What it does |
| --- | --- | --- |
| `bt_torrents` | `read` | the torrents in short (state, why held, error, progress, size, rates, peers, ratio, time left), by state, category and name (50, at most 200), with the alternative rates |
| `bt_torrent` | `read` | a torrent's status, its first 100 files with their priorities, its first 50 peers, and its trackers and web seeds |
| `bt_tracker_stats` | `read` | the tracker's totals and refusals by reason, and the first 50 swarms (the allow-list's, or a public tracker's by info hash) |
| `bt_rss` | `read` | the RSS auto-download's feeds (last poll, result, counts) and rules, and the latest items seen; a feed's URL as scheme, host and last path element |
| `bt_add_propose` | `propose` | a torrent added by magnet link or .torrent URL, in a category, paused or sequential |
| `bt_pause_propose` | `propose` | torrents paused, by ID (at most 100) |
| `bt_resume_propose` | `propose` | torrents resumed, by ID (at most 100) |

**What reaches the model.** No passkey: a torrent's magnet link is left out, a tracker's URL keeps
its scheme, host and last path element (`https://tracker.example/[redacted]/announce`), a web seed's
loses its user and query, peers their IDs, and no tool reads a user's passkey (the Tracker page
does, for the person). **BitTorrent steps** join the proposal's media steps (`media` in its view
and in the apply's answer): checked on what runs now (the role and its client run; a magnet link
names its torrent and the client does not hold it yet, or holds it only as `bt_stream` added it, kept
then as an ordinary torrent; a URL is http or https; the category is the client's; the torrents
named exist, and those already paused, or not paused, are left out with a note), then applied after
any config change, in order, through `/bittorrent/torrents` as the person who applies the proposal.
A torrent removed meanwhile makes the proposal no longer check; one removed between the check and
its step is counted as gone. On a manager, the read tools take `member`.

### WebDAV

The [WebDAV](webdav.md) handler's shares (I237–I242) are read with two read tools, and a lock is
removed through a proposal, as the media and BitTorrent steps are:

| Tool | Level | What it does |
| --- | --- | --- |
| `webdav_shares` | `read` | the directories served now: each one's root, where its locks are kept (`memory`, or `redis` with `shared_locks`), the locks held against their bound, the routes serving it, its requests by method, bytes uploaded and downloaded, uploads ok and failed, and the requests refused for a busy disk |
| `webdav_locks` | `read` | the locks held: root, path, id, depth, scope, the user whose lock it is, its owner and when it ends; by share, and paged |
| `webdav_unlock_propose` | `propose` | locks removed, by id, for a client that crashed and left one behind |

A share's settings, its users and its read-only lists are the config's: `config_get` with `routes`
shows the routes whose handler is `webdav`, with their middleware. **What reaches the model**: a
lock's token reaches it as the lock's `id`, which is what a removal names, and no password hash
does, as the config's redaction takes them. The step joins the proposal with the media and
BitTorrent ones, runs after any config change and in order with them, through
`DELETE /webdav/locks/{token}` as the person who applies it; a lock that went meanwhile is counted
gone. The skill `webdav-setup` sets a share up and finds why a client is refused or a file is
locked; the shares and locks on the WebDAV page have **Ask AI** buttons that run it.

### Across a cluster

On a manager of other fits (`admin.cluster`), the assistant also reads the cluster and proposes
changes across its members (I153): the tools `cluster_members`, `cluster_templates`,
`cluster_rollouts`, `cluster_metrics`, `cluster_certs`, `cluster_log_tail` and `cluster_bittorrent`
(the members' BitTorrent roles and distributions), a `member` argument on the read tools
that read the Admin API, and `rollout_propose`, `cluster_op_propose` and `drift_fix_propose`, which
make a rollout plan or a checked operation that a person starts on the Cluster pages with its own
confirm, never a step of the conversation's proposal. At the write level, `admin_exec` takes
`member` too and runs its request on that member's Admin API through the manager, with the roles,
read-only and schema gates the cluster guide describes. The user's roles on the manager and the
assistant's level are both checked, the narrower winning, and no member's credential reaches a
model. The skills `fleet-health`, `rollout-planner` and `cluster-drift` are offered there only. See
[the assistant on a manager](cluster.md#the-assistant-on-a-manager).

### Migration and security review

Two of the built-in skills do whole tasks, and fit checks them on fixed sets of configs.

**`migrate`** moves a config from nginx, Caddy or Traefik to fit: pasted after `/migrate`, with
the input `from` (`nginx`, `caddyfile` or `traefik`) when it is not plain. nginx and Caddyfile text
go through `adapt_convert`, the converter of `fit adapt`, first; its warnings, each with its source
line, are what the model converts by hand (nginx's `allow` and `deny` as a `remote_ip` match beside
a route answering 403, `expires` as a `Cache-Control` header) or names as not converted. Traefik's
YAML (entry points, routers, services, middlewares) and its Docker labels have no converter: the
model converts them by the mapping of [Migrating from Traefik](migrating-from-traefik.md). The
result is merged into the running config: fit's listeners, routes and upstreams are kept, a listener
on an address fit listens on already is reused, names that clash are renamed, and neither `admin`
nor a secret is written, so a route guarded by passwords the config cannot carry answers 401 until
they are added on the page. It is checked with `config_validate`, and becomes one proposal, whose
`unconverted` lists each item not carried over, with its source line, why, and the closest fit has.
The panel and the Proposals page show the list with the diff; the proposal is applied as any other.

**`security-review`** reads the config, the status and the certificates, and writes its findings
one a line, as ``- **high** `routes[2]` (admin-panel): what is wrong. Fix: the change.``, the most
severe first, then what it checked and found fine. It looks at least for the console reachable from
everywhere, plain HTTP beside HTTPS without a redirect, certificates near expiry, client
certificates asked for but not required, routes to internal or metadata addresses for anyone, admin
or internal routes without auth, uploads and logins without limits, `trusted_proxies` trusting every
address, directory listings and dotfiles served, very long timeouts, and secrets written in the
config. Asked to, it proposes each fix it can, one step per finding; a change to `admin` or to a
secret it describes for the file instead.

**The evaluation.** `assistant/testdata/eval` holds the two sets: five configs to migrate (two of
nginx, a Caddyfile, a Traefik YAML and Docker labels), each with requests and where they must go
once its proposal is applied on a small running config, and the items it must name as not
converted; and two fit configs with planted problems, each with the findings the review must make,
by member. `make assistant-eval` runs them against a model:

```bash
FIT_EVAL_KIND=anthropic FIT_EVAL_MODEL=claude-sonnet-5-5 FIT_EVAL_API_KEY=... make assistant-eval
```

It reports, case by case, whether the proposal checks (as `fit validate` checks a config: loaded
and compiled), is applied and keeps the routes, how many of the items not converted it names, and
how many planted problems the review finds, with the calls and tokens each took; and then how many
cases of each set pass. `FIT_EVAL_BASE_URL`, `FIT_EVAL_API_VERSION` and `FIT_EVAL_CONTEXT` set the
provider as `admin.assistant` would, `FIT_EVAL_CASES` picks cases by a regular expression,
`FIT_EVAL_REPORT` writes the report as JSON, and `FIT_EVAL_RECORD=1` writes the model's answers
back as each case's `recorded.json`. Files a config names that are not on this machine
(certificates, a static root) stand for those on the machine it came from. CI calls no model:
`go test ./assistant` runs the same sets against the recorded answers, and every case must pass.

### The MCP server

`admin.assistant.mcp`, off when left out, serves the assistant over the
[Model Context Protocol](https://modelcontextprotocol.io) at `/mcp` on the console's address, so that
outside agents — Claude Code, Cursor, a client of an MCP SDK — use what the panel uses:

| MCP | What fit serves |
| --- | --- |
| tools | the registry's tools the token's level allows under the settings, with their schemas, results redacted and cut as for the model; not `ask_user` nor the page tools, which need the person and the open page |
| prompts | the enabled skills, each skill's inputs its arguments; a prompt is the skill's prompt with the tools it uses |
| resources | `fit://config/base`, `fit://config/effective`, `fit://status`, `fit://versions`, `fit://schema`, `fit://docs/reference` and each of its chapters; templates `fit://schema/{path}`, `fit://versions/{n}` and `fit://docs/reference/{chapter}`; redacted as for the model, at most 1 MiB each |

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

An agent authenticates with an **MCP token**, made on the workbench's **Assistant → MCP** page: a
name, a level (`read`, or `propose` for a user whose level is `propose`, `apply` or `write`), a
number of
days (at most `max_token_days`, 90) and, if wanted, the addresses it is used from. The token is
shown once — fit keeps only a SHA-256 of its secret, in the store's section `assistant.mcp`, or in
memory until fit restarts without a store — and is revoked on the same page. A token's calls have
its level within its user's level in the settings in use at each request, so a user lowered to
`read` or `off` takes their tokens with them; a token's user no longer a console user is refused.
A user sees their own tokens; one whose level is `apply` or `write` sees and revokes everyone's.

A token whose level is `propose` is offered the propose tools: each adds a step to the token's one
pending proposal, kept in a conversation of its user's named `MCP: <token name>`, and answers with
the proposal's ID and a link to the **Proposals** page. There is no apply tool: the proposal is
applied only there, by a user whose level is `apply` or `write`, with the Apply click and the
dialog's confirm,
as every proposal is. A token's propose calls run one after another, so that its proposal takes one
step at a time.

The transport is Streamable HTTP, for both of the protocol's eras: revision `2026-07-28`, stateless,
whose every request carries its version in `_meta` and the headers `Mcp-Protocol-Version`,
`Mcp-Method` and `Mcp-Name`, which fit checks against the body (`server/discover` answers what fit
serves); and `2025-11-25`, `2025-06-18` and `2025-03-26`, which open a session with `initialize`
(`Mcp-Session-Id`, ended with `DELETE`). A request is a `POST` of one JSON-RPC message; `tools/call`
is answered as an SSE stream (pings while the tool runs, then the result) to a client that accepts
one, the rest as JSON; a stream the client cuts cancels the call, and `GET` answers `405`, as fit
sends nothing unasked.

Each request is checked, in this order: the caller's address against `allow` (loopback when left
out; `403`), the token in `Authorization: Bearer` (`401` when missing, wrong, revoked or expired),
the token's own addresses (`403`), the user's level (`403` when `off`), and the token's bounds:
`max_calls_per_minute` (120) and `max_concurrent_calls` (4) answer `429` with `Retry-After`,
`max_request_bytes` (1 MiB) `413`, and `max_sessions` (4) ends the session used least recently,
`session_idle_timeout` (1h) an idle one. A tool call runs on the console's pool within 30 seconds;
a client that takes nothing of its stream is cut a minute after its queue passed the watermark.
Every tool call, resource read and prompt is in the audit log with the source `mcp` and the token's
name. The console's `Origin` check refuses browsers of other sites, as for every request.

To add fit to Claude Code, with the token in place of `<token>`:

```sh
claude mcp add --transport http fit http://127.0.0.1:2020/mcp --header "Authorization: Bearer <token>"
```

A client configured by JSON (Cursor, a project's `.mcp.json`) takes
`{"mcpServers": {"fit": {"type": "http", "url": "http://127.0.0.1:2020/mcp", "headers": {"Authorization": "Bearer <token>"}}}}`.
The MCP page shows both with the console's own address. fit's assistant calls no outside MCP
server.

The endpoints of the page are `GET /api/m/ai/mcp` (the server on or off, its settings with their
defaults, the endpoint, and the tokens, never their hashes), `POST /api/m/ai/mcp/tokens`
(`{"name", "level", "days", "allow"}`: `{"token", "view"}`, the token shown this once; `409` for a
name taken or past `max_tokens_per_user`) and `DELETE /api/m/ai/mcp/tokens/{id}`. The settings are
saved with the assistant's through `PUT /api/m/ai/settings`.

## Managing other fits

A fit with `admin.cluster` is a **manager** of other fits, its members: it keeps their addresses and
an administrator's credentials in its store, reads each one's state, and shows them in the
workbench's **Cluster** menu (Overview, Nodes and a page per member), served as the console module
`cluster`. `fit run -admin` with a config of `admin.cluster` alone runs one.
[Cluster management](cluster.md) describes the pages, how members are reached and trusted, what can
go wrong with each, the module's API, and how to reach members behind NAT; the design is
[decision 033](decisions/033-cluster-management.md).

## Roles' pages

The [LLM feature](llm.md)'s and the [tunnel](tunnel.md)'s roles can also have pages of their own,
each set by the role's `console`: the same fields as `admin.console`, but `address` is required, and
served on the listeners' fib engine, as a role on a machine without `admin.console` needs. Each
serves the same workbench, with the role's module alone in its menu. Their users, logins, lockouts,
sessions, `access` and the TLS rule work as the console's do, with tables of their own. What a role's pages
change, on its own console or as a module of `admin.console`'s workbench, is written back into its
member of the config, applied by the same path as the console's changes, so it shows in the
config history page and, with a store, is sealed in the store. The config's own pages edit the same
members as a whole: a role's pages are for working with the role, the config's for the config.

## The workbench's modules

The pages are plain HTML, CSS and JavaScript in `app/workbench/web`, embedded in the binary and
served from memory, with nothing fetched from elsewhere. `core/` holds the library every module uses
(`ui.js`, `ui.css`) and the workbench (`workbench.js`); each module is a script that registers itself
with `WB.module`, naming the server module whose API it calls, its place in the menu and its pages.
A module shows when the console serving the page serves its server module. A module may also put a tool in
every page's top bar (`topbar`, as the assistant's button), and a page may say what it has selected
with `WB.select`, which `WB.page` hands the assistant's panel with the page shown. A page makes an
Ask AI button with `FitAI.askButton(spec)` (`ai/ask.js`), where `spec`, or a function returning it
at the click, is `{skill, message, inputs, selection}`; the button is `null` while the assistant is
off for the user, so a page checks for `window.FitAI` and places what it gets. A menu node or entry
of a dynamic `nav` may carry `ask`, the same spec, for a button on its row.
