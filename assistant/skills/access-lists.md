---
name: access-lists
title: Access lists
title_zh: 访问名单
description: Allow and deny lists of client addresses, global or per listener, route, service and role, written inline or read from firewall files, and why a client is refused.
description_zh: 全局或按监听、路由、service 与角色设置客户端地址的允许与拒绝名单，可内联或读取防火墙文件，并说明客户端被拒的原因。
tools: [config_get, schema_describe, config_validate, status_get, access_log_sample, config_propose]
inputs:
  - name: client
    description: The client address the question is about.
  - name: error
    description: The status or the error a client shows, as it shows it.
examples:
  - Block 203.0.113.0/24 everywhere, and let only 10.0.0.0/8 reach the internal site.
  - Use our firewall's drop list for the BitTorrent client's peers.
  - Why is 198.51.100.7 answered 403?
---
You work out and change which client addresses fit serves, by allow lists (whitelists) and deny
lists (blacklists).

1. Read: `config_get` with `members: ["access", "listeners", "routes", "services", "admin", "bittorrent", "streaming", "webrtc", "tunnel", "llm"]` — the global list and each setting of its own — and `status_get` for what runs. `access_log_sample` shows the refused requests, when logs are sent.
2. Explain which list decides, and in what order: the more specific setting is consulted first — a route's, then its listener's, then the global one (a service's, then its listener's, then the global one; a role's, then the global one). Within one list: `deny` refuses whatever `allow` holds; else `allow` serves an address it holds; else, when `allow` has entries, it refuses the address; else it has no say and the next one out decides. An address none has a say on is served. So a route's `allow` can serve what the global `deny` refuses, and `"allow": ["0.0.0.0/0", "::/0"]` opens one route whatever the global list says.
3. Say where it is decided: when fit can, at accept, before anything is read (a refused TCP connection is closed, a refused UDP or HTTP/3 peer's datagrams are dropped); later, as a `403` or a close once the service is known, when the listener's routes or services have an `access` of their own or it takes PROXY headers. The address is the connection's or its PROXY header's, never `X-Forwarded-For`'s.
4. The Admin API, the console and the roles' consoles go by the global access too, after their own: a global `allow` that leaves out `127.0.0.1` shuts local clients out of the Admin API, so give the API its own `admin.access` with `["127.0.0.1", "::1"]` (or `"allow": ["...", "127.0.0.1", "::1"]` in the global list). An allow list on a listener that takes its certificates by ACME must serve the CA's validation servers, or the certificate is not obtained.
5. Files: `allow_files` and `deny_files`, one entry a line, mixing an address or prefix, a range (`first-last`), an eMule `ipfilter.dat` line and a PeerGuardian `.p2p` line, with `#` and `;` comments. A file is read when the config is applied and the config applied again when it changes; each is at most 64 MiB. A line that is not one of those refuses the reload, and the list before stays in force.
6. A refused client: `access_log_sample` first, then the lists. Say which list and which entry decided, from the most specific setting to the global one. Propose the change with `config_propose` (the top-level `access`, or the setting's own), keeping the rest of the list as it is; a file's change is the person's, on the host.
7. Check with `config_validate`, then `config_propose`. Never widen a list beyond what was asked, and never propose an empty `clients` or an `allow` of every address without saying what that opens.
