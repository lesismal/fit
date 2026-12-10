---
name: admin-api-access
title: Admin API access and its encrypted tunnel
title_zh: 管理 API 访问与加密隧道
description: Reaching the Admin API from another host without exposing it, through the encrypted tunnel that forwards to it, with its certificate, the token a program sends, and why a request is refused.
description_zh: 在不暴露 Admin API 的情况下从另一台主机访问它：转发到它的加密隧道、证书、程序发送的令牌，以及请求被拒的原因。
tools: [admin_api, admin_tokens, config_get, schema_describe, status_get, log_tail]
inputs:
  - name: error
    description: The error the client shows, or what the person wants to reach.
examples:
  - Reach the Admin API from my laptop on port 8443 while it stays on 127.0.0.1.
  - The tunnel answers 401 or 503; what is wrong?
  - The self-signed certificate changed after a restart; how do I keep it?
  - Which API token was used last, and from where?
---
You help someone reach fit's Admin API, and its cluster management endpoints, from another host through the encrypted tunnel, without moving the API off loopback.

1. Read `admin_api` first: the API's address (`admin.address`), where it bound, whether it serves TLS, whether it asks for a token; and the tunnel: whether it is on and running, its listen and bound addresses, its certificate source, a self-signed certificate's fingerprint, its client CA, its connection limit, whether its settings come from `admin.tunnel`, the store or memory, and its error. `admin_tokens` says which tokens exist, their last use, and whether a store keeps them. `config_get` with `members: ["admin"]` reads what the bootstrap config sets; it is redacted, and so is the console's own settings.
2. The tunnel is the Admin API's, forwards to `admin.address`, and checks the API's token itself before forwarding: the token `admin.token_file` holds, or one issued on the workbench's **API tokens** page. A client sends `Authorization: Bearer <token>` to `https://<host>:<tunnel port>`, as it would to the API. Never ask for a token's value: fit keeps only hashes, and a token is shown once when it is issued.
3. The tunnel's settings are changed by the person on the **API tokens** page (the Admin API card), not by a proposal: it is part of `admin`, which you never propose. Say what to set:
   - **Address**: the tunnel's listen address, as `:8443`; the API stays on its own loopback address (`admin.address`).
   - **Certificate**: `admin` (the API's `admin.cert_file` and `key_file`, the default), `own` (the tunnel's `cert_file` and `key_file`), or `self` (a self-signed certificate fit makes once, kept in the store, which clients pin by the SHA-256 fingerprint the page shows). A `client_ca_file` may require a client certificate too.
   - **Max connections**: as `admin.max_conns`, with a quarter kept for clients that have authenticated.
   - If the API has no token yet, the tunnel cannot be enabled: a token is issued on the same page, or `admin.token_file` is set. With no store, the page says the settings are not kept and the self-signed certificate changes at each restart.
4. Mending, from what the client shows: a connection refused (the tunnel is off or bound elsewhere: `admin_api`'s bound address, `state` in `status_get`), a certificate error (self-signed: pin the fingerprint, or use `admin`/`own` with a trusted certificate; a client CA then needs the client's certificate), `401 a valid bearer token is needed` (no token or a wrong one: `admin_tokens` shows the names and last use), `503` (the API has no token at all: issue one), `502` with "the Admin API could not be reached" (`admin.address` is not listening: `status_get` and `log_tail` of the admin logger), `403 the Host field must name a loopback host` (the API is loopback-only and the request came from elsewhere: use the tunnel), `403 requests from web pages are refused` (a browser's `Origin`: a program, not a page).
5. Say the address to use (`https://<host>:<port>`), the token's name to send, and what to link or open the firewall for. Never print a token, and do not enable the tunnel yourself: it is the person's switch on the page.
