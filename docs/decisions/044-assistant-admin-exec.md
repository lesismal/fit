# 044: The assistant executes Admin API requests

[English](044-assistant-admin-exec.md) | [简体中文](044-assistant-admin-exec.zh-CN.md)

Status: accepted (2026-12-11). Builds on [decision 043](043-ai-write-access.md), the assistant's
write level and the person's confirmation, and [decision 033](033-cluster-management.md), the
manager and its members. It amends 033's `member`: the read tools' `member` still never writes,
and `admin_exec`'s is the one write channel to a member, under the gates in item 6 below.

Amended by [decision 046](046-assistant-save-needs-confirmation.md): confirmation cannot be turned
off, so every `admin_exec` request other than a `GET` waits for the person and `confirm_writes` is
retired.

## Context

The write level (decision 043) gave the assistant three ways to save a config change, apply a
proposal and save a page's draft, and nothing else: every operational action an Admin API client
makes — a reload, a rollback, a reconcile, a cache purge, a log rotation or cleanup, a media
library's rescan, a torrent's pause or recheck, a sync pipeline's pause or snapshot, a streaming
channel's skip — had no tool, so the assistant could explain it and had to ask the person to click
it on a page. The person asked (2026-12-11) for the assistant to execute operations on the local fit
and on a manager's members, with the panel's confirmation by default and protected paths that it
never calls.

A manager already reaches its members through the node switcher, as the person, with their roles
and the manager's audit log (decision 033). The assistant needed the same channel, under the same
gates, rather than a second one of its own.

## Decision

1. **`admin_exec`, one Admin API request.** A write tool of the group `admin` and level `write`
   (`KindWrite`), whose arguments are `summary` (what the request does and changes, which the
   person reads on the card), `method` (`GET`, `POST`, `PUT`, `PATCH` or `DELETE`), `path` (from
   `/`, cleaned, escaped, without `?`, `#` or a control character), `query` (without `?`), `body`,
   `body_format` (`json`, the default with a body, or `text`), `if_match`, and `member` (on a
   manager). The call is made in process through the console's own Admin API object, as a program
   with the API's authority would: no listener, token or network hop is involved, so the API can
   stay on loopback, and the console's own API is never reached. A `GET` has no body.

2. **A GET runs at once; every other method is a write.** A `GET` changes nothing and runs at once,
   so the model can read a state no read tool answers, before or after a change. Any other method
   goes through the write tools' one path: it ends the answer with a confirmation card showing the
   summary, the method, the path, the query, the member and the body, with **Apply** and **Cancel**,
   and nothing is sent until Apply; with the user's `confirm_writes` off it runs at once. It is made
   exactly once: a replay or a confirm after a cancel is refused `409`, and nothing is retried by
   itself. An exec names no config ETag of its own (`base_etag` is empty), since its request is no
   config change, so a config that moved on does not expire it; a request that changes the config
   with `If-Match` names the ETag itself, and the Admin API answers `412` as it does for a program.

3. **Some paths are never called.** Whatever the method: `/tokens` and `/api-tokens` (a token is
   shown once, to the person who asks for it), `/admin-api` (it can lock the person out of the
   API), `/config/import` and `/config/export` (a whole config with its secrets), and
   `/node/managed` (a manager's record of what it owns in a node's config). The console's own API
   is not the Admin API and is never reached. The refusal says why, and the assistant names the page
   the person does it on.

4. **One redacted, bounded result.** The model, the panel and the audit log see the status the API
   answered, the body redacted and cut to `max_tool_result_bytes`, the ETag it sent, and the member
   it ran on. A JSON body is redacted as `config_get` redacts it: the members no tool hands a model
   (`admin.assistant`, `admin.console.users`, `admin.store`, `admin.address`,
   `admin.token_file`) are left out of `/config` and `/config/effective` and of a
   `GET /config/<pointer>`'s own subtree; a pointer that names one of them shows none of it, and one
   that names a secret shows none of it either, unless it is the selector a secret keeps — a
   `rate_limit`'s `key`, `ip`, `route` or `header:Name` — which `config_get` shows too. The request's
   arguments are bounded as a write's (256 KiB).

5. **The confirmation and the audit.** A confirmed exec is a write like the others: its decision is
   audited with the user, the conversation, `method`, `path`, `query`, the status, the result and
   the outcome (`applied`, `cancelled`, `failed`), and the panel keeps the card, its status and its
   result in the conversation, so a refresh or a reconnect shows what was made. It is a distinct
   kind, `exec`, so the Audit log page filters it and shows the method, the path, the member and the
   status; a failure there has **Ask AI**.

6. **On a manager, through the manager's gates.** `member` runs the request on that member's Admin
   API through the manager, as the node switcher does: a `GET` needs the role `viewer` on the
   member, and any other method the role `admin` on it; a write also only while the manager can
   write its members (its document is not read-only) and the member runs this manager's config
   schema. The gate is deliberately stricter than the switcher's, which passes the text
   conversions, Check and a dry run without the admin role: every request `admin_exec` sends that
   is not a `GET` is a change the person confirmed, and it is recorded before it is sent. The
   manager's audit log takes it as action `node.api` with the detail `admin_exec: METHOD path:
   status`, and `, config version N` when the answer carries the version, with the member's version
   before and after, and the digest of the body, never the body; an unanswered request is
   `unknown`, and one that cannot be recorded is refused. The assistant's level on a manager is
   capped by the roles, so only a cluster-wide admin reaches `write`. A request waits 25 seconds at
   most, bounded again by `admin.cluster.timeout` and `max_response_bytes`.

7. **The content ships with it.** The system prompt says when to call it — the read and write tools
   first, the state read before a change, the summary naming what changes, a GET running at once,
   the protected paths, the confirmation and the report of the status, the config version and the
   warnings, and a `409`, a `412` or a failed request meaning read again and try once more — and the
   manager note says what `member` does. The Functions page words it in both languages, the
   `admin-ops` skill says how, the console guide has the arguments, the card, the result, the audit,
   the protected paths and the member gates, the cluster guide has the gates and the audit, and the
   panel, the audit page and the failed card have **Ask AI**. MCP is unchanged: a token's level is at
   most `propose`, so no write tool, `admin_exec` included, is served there.

## Alternatives rejected

- **A tool per operation** (a reload tool, a purge tool, a rollback tool): each is a wrapper around
  an endpoint with its own check, audit and documentation, and the set falls behind the Admin API;
  one tool with the API's own words and one confirmation path covers them all, and the skill and the
  prompt say which calls are right.
- **A shell or an SSH session on the member**: far more than the Admin API grants, unauditable per
  request, and a second security boundary to defend.
- **A general HTTP client to any host**: the point is this fit's Admin API in process, not a scanner;
  the tool's path is a path, not a URL, and there is no host to choose.
- **Confirming a GET too**: reads would cost a click each, while the GET is exactly the read-after-
  write the model needs; a GET changes nothing, so there is nothing to confirm.
- **Opening the token and `admin-api` paths with confirmation**: a token shown once cannot be audited
  or taken back, and a bad `admin-api` write locks the person out of the API; a person who needs one
  does it on its page.
- **A separate manager-level exec endpoint**: the node switcher's channel already exists, with the
  roles, the read-only and schema checks and the audit log; a second one would drift from it.
- **Using the assistant's own authority on a member**: it would do more than the user may, which the
  roles of a manager forbid everywhere else.

## Consequences

- `assistant/admin_exec.go`: the tool, the argument checks, the refused paths, the in-process call
  and the member call through the manager; `assistant/write.go` still owns the confirmation, the
  exactly-once and the audit; `assistant/admincall.go` and `assistant/redact.go` the redaction, with
  `execHide` and the `/config/<pointer>` handling.
- `cluster/assistant.go` (`MemberExec`) and `cluster/passthrough.go` (`auditedVia`, `ActionAPI`):
  the member's gates and the `node.api` entry with the `admin_exec: ` detail.
- The `Write` keeps `method`, `path`, `query`, `body`, `body_format`, `if_match`, `member`,
  `status_code` and `result`; the conversation keeps the exec across refreshes and restarts; the
  panel's card and the audit page's `exec` kind and Admin API column; the prompt and the manager
  note; the `admin-ops` skill; the Functions page's words; the console and cluster guides, both
  languages; this decision.
- No new endpoint: `POST /api/m/ai/writes/{id}/confirm` and `/cancel` decide an exec as they decide a
  write; a failed request answers `422` with the status and the answer.
- Tests: the in-process call, the confirmation and its exactly-once, the refused paths, the
  redaction of `/config` and a pointer, the GET's direct run, the member's gates and audit.
