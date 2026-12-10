# The Admin API and its encrypted tunnel

[English](admin-api.md) | [简体中文](admin-api.zh-CN.md)

fit's Admin API reads and replaces the running config, and a manager of other fits serves its
cluster's endpoints there too. It listens on a loopback address by default. An **encrypted tunnel**
lets programs on other hosts reach it over TLS while the API itself stays on loopback. Both
listeners are configured on the workbench's **API tokens** page and listed on the **Listeners**
and **Overview** pages. The design is [decision 041](decisions/041-admin-api-tunnel.md).

- [The API's listener](#the-apis-listener)
- [Tokens](#tokens)
- [The encrypted tunnel](#the-encrypted-tunnel)
- [Certificates](#certificates)
- [Checking certificate files](#checking-certificate-files)
- [Using it](#using-it)
- [The workbench's page](#the-workbenchs-page)
- [Troubleshooting](#troubleshooting)

## The API's listener

`admin.address` is where the API listens, `127.0.0.1:2019` when left out; it may be a Unix socket
(`unix/<path>`). It is read when fit starts, so a change takes a restart. An address off loopback
needs `token_file` and TLS (`cert_file` and `key_file`) so that the token is never in the clear; a
loopback API asks for no token until one exists. The API is served over HTTP/1.1, with
`admin.max_conns` connections, timeouts and a bounded header.

The tunnel forwards to this address. While the tunnel is on, the address must be loopback or a
Unix socket: the hop between the tunnel and the API stays on this host, and the tunnel is what
secures the outside.

## Tokens

Every request carries `Authorization: Bearer <token>`. The token is `admin.token_file`'s, or one
issued on the workbench's **API tokens** page: named, optionally expiring, revocable, and kept by
its SHA-256 in the store. While the API has any token, every request must carry one; with none, a
loopback API serves local clients without one. The tunnel accepts the same tokens and checks them
before forwarding, so enabling it never exposes an API that has none. See
[API tokens](console.md#api-tokens).

## The encrypted tunnel

`admin.tunnel` is a TLS listener the Admin API starts itself:

```json
{
  "admin": {
    "address": "127.0.0.1:2019",
    "tunnel": {"enabled": true, "address": ":8443", "cert": "admin"}
  }
}
```

| Field | Default | |
| --- | --- | --- |
| `enabled` | `false` | Serve the tunnel. |
| `address` | | Where it listens, as `":8443"`; needed when enabled. |
| `cert` | `"admin"` | The certificate's source: `admin` (the API's `cert_file` and `key_file`), `own` (the tunnel's), or `self` (a self-signed certificate fit keeps). |
| `cert_file`, `key_file` | | The tunnel's own certificate, with `cert: "own"`; read again when they change. |
| `client_ca_file` | | A PEM of CAs a client's certificate must chain to, a second factor beside the token; any source may set it. |
| `max_conns` | `16` | The connections kept open at once, a quarter for clients that authenticated; one that has not made an authenticated request in 5s is closed. |

The tunnel is a net/http server, off fib's workers: it checks the token, then forwards the request
to the API's bound address with an HTTP/1.1 reverse proxy, bodies and server-sent events streamed
as they come. The API checks the token again. When the API itself serves TLS, the loopback hop uses
HTTPS without verifying the API's certificate; the external TLS is what clients verify.

The bootstrap block is what fit starts with. The **API tokens** page changes the settings in the
store's `admin_tunnel` section and applies them at once, no restart; the store's settings win over
the block, and **Reset to admin.tunnel** removes them and applies the block again. Without
`admin.store` the page's settings last until fit restarts, and a self-signed certificate changes
at each restart.

## Certificates

- **The API's** (`cert: "admin"`, the default): the tunnel serves `admin.cert_file` and `key_file`.
  Those files make the API itself serve TLS as well; the two share the certificate. A certificate a
  tool renews outside fit is picked up without a restart, as the API's is.
- **The tunnel's own** (`cert: "own"`): its `cert_file` and `key_file`, independent of the API's.
- **Self-signed** (`cert: "self"`): fit makes an ECDSA P-256 certificate for `localhost`, the
  address's host and the machine's name, valid ten years, keeps it in the store's
  `admin_tunnel_cert` section, and the page shows its SHA-256 **fingerprint**. A client checks
  the certificate it was served against that fingerprint, for example with

  ```sh
  openssl s_client -connect fit.example.com:8443 -servername fit.example.com </dev/null 2>/dev/null |
    openssl x509 -noout -fingerprint -sha256
  ```

  and trusts it, or pins it, as it does any certificate: `openssl s_client -showcerts` gives the
  PEM to add to a client's trust store, and a program that pins compares the certificate's
  SHA-256 itself. Without a store the certificate is made again at each start, and clients must
  pin or trust the new one.

`client_ca_file` asks for a client certificate too, on any source: a program presents it besides
the token, and a browser session would need a certificate in its key store.

## Checking certificate files

`GET /tls/inspect?cert_file=…&key_file=…`, with the two fields repeated for more pairs, or
`POST /tls/inspect` with `{"certificates":[{"cert_file":…,"key_file":…}, …]}`, answers what each
certificate and key file pair says: its names, subject and issuer, serial, validity, key type,
chain and SHA-256 fingerprint, or the error that keeps the pair from loading. At most 100 pairs are
read at once, each file up to a megabyte; nothing of a key is returned but its type. The workbench's
certificates page uses it to show a configured certificate, and to refuse a duplicate, before Save
and apply serves it.

## Using it

Directly on the host, with a token (or without one, on a loopback API that has none):

```sh
curl -H "Authorization: Bearer $FIT_TOKEN" http://127.0.0.1:2019/status
```

From another host, through the tunnel:

```sh
curl -H "Authorization: Bearer $FIT_TOKEN" https://fit.example.com:8443/status
```

The same address and token serve `fit cluster`'s manager API (`/cluster/...`), a manager's
`admin_api` access to a member (give the member's URL as `https://host:8443`), and anything else
that speaks the Admin API. A manager whose member is reachable only through a tunnel adds it by
URL with the tunnel's port; the member's own `admin.address` stays on loopback.

## The workbench's page

**Account → API tokens** has an **Admin API** card above the tokens:

- **Admin API listener**: `admin.address`, where it bound, its protocol and whether a token is
  required; read-only, since the address comes from the bootstrap config and takes a restart.
- **Encrypted tunnel**: its state (running or off, where it comes from, its bound address, a
  self-signed certificate's fingerprint, its last error), and the form: enabled, address,
  certificate source (with the files for `own`), client CA and connection limit. **Save the
  tunnel** is reviewed first and applies at once; **Reset to admin.tunnel** goes back to the
  bootstrap's. The page warns when no store keeps the settings, when the API has no token (the
  tunnel cannot be enabled yet), and shows a `409`/`400` a change is refused with.
- The **API tokens** table below issues, lists, expires and revokes the tokens.

The **Listeners** page lists both, under the roles' listeners, and the **Overview**'s listener
block lists them too, each linking back to this page. The **Ask AI** button beside the tunnel
starts the `admin-api-access` skill with the state, which explains a refusal and says what to set
(never a token).

## Troubleshooting

- **`503` "the Admin API has no token"**: the tunnel is on but the API has no token at all. Issue
  one on the page, or set `admin.token_file`.
- **`401 a valid bearer token is needed`**: the request has no token, or a wrong, expired or
  revoked one. The tokens table shows each token's expiry and last use.
- **`502` "the Admin API could not be reached"**: the API's own listener is not answering; check
  `admin.address` and `GET /status`.
- **A certificate error**: a self-signed certificate must be pinned or trusted; with `admin` or
  `own`, the client needs the CA that issued it. With `client_ca_file`, the client needs its
  certificate too.
- **`403 the Host field must name a loopback host`**: a request reached the API directly from off
  the host while it is loopback-only. Use the tunnel.
- **A change is refused with `409`**: enabling without a token. **`400`**: the address is not a
  host and port, the certificate source or its files are incomplete, a client CA does not load, or
  the address is in use (another listener, the API, or the console). The running tunnel stays as it
  was.
- **The tunnel is on but not bound**: the page's error says why (a port taken, a certificate that
  does not load); fix it and save again.
