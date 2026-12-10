# 041: The Admin API's encrypted tunnel, managed on the API tokens page

[English](041-admin-api-tunnel.md) | [简体中文](041-admin-api-tunnel.zh-CN.md)

Status: accepted (2026-12-10). Builds on [decision 005](005-admin-api.md), the Admin API and its
token, and [decision 040](040-api-tokens.md), the API tokens the workbench issues. The iteration
is I254 in the [development plan](../dev-plan.md#i254-the-admin-apis-encrypted-tunnel-managed-on-the-api-tokens-page--done).

## Context

The Admin API listens on a loopback address by default, and an address off loopback needs
`token_file` and TLS (005). A person who wanted to reach the API from another host had two
choices: give the API itself a public address with TLS, or put a proxy of their own in front of
it. The person asked (2026-12-10) for a separate encrypted tunnel, configured on the API tokens
page: the API stays on `127.0.0.1`, the tunnel listens on `:port`, and its traffic is relayed to
the API. Both listeners should appear on the Listeners and Overview pages.

## Decision

1. **A dedicated tunnel, not a proxy in the config.** `admin.tunnel` is a TLS listener the Admin
   API's own server starts and owns; it forwards each request to `admin.address`. The API's own
   address must be a loopback address or a Unix socket while the tunnel is on, so the hop between
   the two never crosses a network. The tunnel is not an engine listener or a route: it is part of
   the Admin API, so it cannot be edited away into an unprotected proxy, and it is reported with
   the API.
2. **The token is checked at the tunnel.** The tunnel accepts the `admin.token_file` token or one
   the store keeps, exactly as the API does, and marks the connection authenticated as the API's
   own guard does; the API checks it again. Without any token the tunnel answers `503` and says to
   issue one, so enabling it can never expose an open loopback API, and enabling it from the page
   without a token is refused with `409`.
3. **`admin.tunnel` is the default; the store is the live setting.** The block holds `enabled`,
   `address`, `cert`, `cert_file`, `key_file`, `client_ca_file` and `max_conns`. The workbench's
   **API tokens** page (the Admin API card) writes the same fields to the store's section
   `admin_tunnel`, which wins over the block, and applies the change at once: a new listener is
   bound, the old one closed, and a change that cannot be served leaves the running tunnel as it
   was. "Reset to admin.tunnel" removes the section and applies the block again. Without
   `admin.store` the settings are in memory only, and the page says so.
4. **Three certificate sources, the Admin API's by default.** `cert: "admin"` (the default) serves
   `admin.cert_file` and `key_file`; `"own"` uses the tunnel's `cert_file` and `key_file`; `"self"`
   makes a self-signed certificate once, keeps it in the store's `admin_tunnel_cert` section, and
   shows its SHA-256 fingerprint for clients to pin. Any source may ask for a client certificate
   through the tunnel's `client_ca_file`, a second factor beside the token. File-based sources are
   reloaded when their files change, as the API's are.
5. **A forwarder, streamed and bounded.** The tunnel is a net/http server, off fib's workers, with
   the API's timeouts and header bound, `max_conns` connections (a quarter kept for clients that
   have authenticated, as the API keeps them) and the connection closed 5s after it is accepted
   unless it has made an authenticated request. It forwards with an HTTP/1.1 reverse proxy to the
   API's bound address, request and response bodies and server-sent events streamed as they come.
   When the API itself serves TLS, the loopback hop uses HTTPS and does not verify the API's
   certificate: the external TLS is what clients verify, and the hop is on this host.
6. **Both listeners are reported.** `GET /admin-api` and `GET /status` carry `admin`: the API's
   configured and bound addresses, whether it serves TLS, whether it asks for a token and whether
   that is enforced; and the tunnel's settings, source, bound address, running state, fingerprint
   and error. The **Listeners** page and the **Overview**'s listener block list both, through
   `gateway/listeners.js`, with a link to the page that changes them. `PUT /admin-api/tunnel` sets
   and applies the tunnel, `DELETE /admin-api/tunnel` resets it, both behind the API's token or the
   console's login and its cluster-admin check.
7. **The assistant reads them, never changes them.** `admin_api` and `admin_tokens` report the
   listeners, the tunnel and the tokens (never a secret, and not the API's own address, which the
   tools redact as `admin.address` is), and the `admin-api-access` skill explains, diagnoses and
   tells the person what to set. The tunnel is part of `admin`, which the assistant never proposes
   a change to: a security setting is turned on by a person on the page.

## Consequences

- Reaching the API from another host is now: issue a token, enable the tunnel, and send the token
  as `Authorization: Bearer` to `https://host:port`. The API's own address stays on loopback and is
  not shown to the assistant.
- Changing the tunnel needs no restart; the API's own address still does, as it comes from the
  bootstrap config. A self-signed certificate without a store changes at each restart, and the
  page says so; with a store it outlives a reset.
- A `503` from the tunnel means there is no token at all; a `401` means the request's token is
  missing, wrong, expired or revoked; a `502` means the API itself is not listening. The tunnel's
  last use is the API's, and the tokens' page shows it.
- The tunnel is bounded and audited as the API is: the audit log records its changes under the
  console's user, and the API's own log and metrics do not tell tunnels from direct clients.
