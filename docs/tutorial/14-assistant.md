# Assistant

[English](14-assistant.md) | [简体中文](14-assistant.zh-CN.md)

This is chapter 14 of the tutorial: the workbench's **Assistant** menu, the assistant
`admin.assistant` turns on. Its Settings page edits `admin.assistant` (after a save the settings are kept
in the store); the other pages read what the assistant did. The full description is in
[the console and the store: the assistant](../console.md#the-assistant), and the field tables in
[the config reference: Admin API](../reference/config.md#admin-api).

## What it does

`admin.assistant` (off when left out) turns on the workbench's assistant: the console then serves the `ai`
module and the menu shows **Assistant**. It needs `admin.console`, and is read when fit starts, like all
of `admin`.

The assistant is made of its **providers** (`anthropic`, `openai`, `openai_responses`, `gemini`,
`azure_openai`, `ollama`, `openai_compatible`, and `llm_proxy` — this fit's own
[LLM roles](25-llm.md)), with a default model, each provider with its own timeouts and retries. Its
**keys** are write only: a page shows only whether a provider has a key, where it comes from (the store or
an environment variable) and its last four characters; an `api_key_env` variable is read at every call, and
a key kept in the store comes first. A key is sent only over https, or to a loopback host.

Below the level `write` the assistant only reads: its tools read what this fit runs, on the console's pool,
through the Admin API in process, and every result is redacted and cut. A user whose level is `write` also
has the four write tools: `config_write`, `proposal_apply` and `page_save` save a change after the person
confirms it — in the panel for the first two, in the page's own review for `page_save`, and at once when
the user's `confirm_writes` is off — and `admin_exec` runs one Admin API request in process, at once for a
`GET` and after the person's confirmation for any other method, for an operation no other tool covers: a
reload, a rollback, a reconcile, a cache purge, a log rotation or cleanup, a media, torrent, streaming or
sync action. On a manager, `admin_exec`'s `member` runs the request on that member's Admin API through the
manager, under the manager's roles and audit. The propose tools only add steps to a proposal, which a user
whose level is `apply` or `write` applies on the **Proposals** page.

Every console user has a **level**: `off` (no panel), `read` (the read tools), `edit` (also drafts on the
open page, never submitted), `propose` (also proposals), `apply` (also applies them) and `write` (also saves
changes and runs Admin API requests, with the person's confirmation unless their `confirm_writes` is off,
though a `GET` through `admin_exec` runs at once), each level including the ones before it. A level bounds
what the assistant does for a user, not the user: every console user is an administrator, who can change
the config on the pages and save the Settings page, levels included.

## First steps

1. Add `admin.assistant` with at least one provider to the bootstrap file (see [In .conf](#in-conf)) and
   restart fit; with `admin.store`, the settings can be edited on the console from then on.
2. On **Assistant → Settings**, edit the provider, type its key (or name an `api_key_env` variable), press
   **Test**, and **Read the provider's list** to add its models.
3. Pick the default model, set each user's level (or `default_level`), and press **Save settings**.
4. Open the panel from the top bar of any page and ask; with `propose`, review what it proposes on
   **Proposals**.

## Pages

The menu's pages, in order: **Functions**, **Skills**, **Proposals**, **Audit log**, **MCP** and
**Settings**; the chat panel opens from the top bar of every page.

### Functions

Every tool of the registry, by group (Config, Runtime, Roles, Media, Sync, BitTorrent, WebDAV, Cluster, Logs,
Page, Change, Convert, Agent): the level it needs, whether this user may call it under the settings in use and why
not, what it does, and the JSON Schema of its arguments. The top of the page shows the user's level and the
model in use (whether it calls tools). No read or page tool writes the config, a version or the store: the
page tools only draft into the open page, and the propose tools only add steps to a proposal; at the write
level `config_write`, `proposal_apply`, `page_save` and `admin_exec` do, after the person's confirmation
unless their `confirm_writes` is off. The groups the newer modules added are in [Tools by group](#tools-by-group)
below.

The Config group has `config_sources` beside the config tools: it says where the effective config's
members and elements came from — the base as written (file, store, admin, console or cluster), or a
provider, as Docker containers' labels, a Consul catalog or KV, etcd keys and a Kubernetes cluster's
Gateways and Ingresses — in what order the sources win, and what a provider provided that the config
shadowed because a source before it took the name. The skill `service-discovery` sets a provider up
and finds why a provider's route is not served.

### Skills

Every skill: the 33 built-in ones and those users added. The cluster's three (`fleet-health`,
`rollout-planner` and `cluster-drift`) are offered only on a manager, so a fit that manages no other lists 30;
among them are the sync role's `sync-pipeline`, `bittorrent-setup`, `torrent-troubleshoot`, `webdav-setup`,
`l4-proxy`, `forward-proxy`, `access-lists` and `service-discovery`, `change-review`, which the save review's
**Ask AI** runs, `save-config`, which makes a config change and saves it, and `admin-ops`, which runs the
operational Admin API requests no other tool covers. Each shows its title and what it is for in the
workbench's language, the tools it names (those this user may not call marked, with why) and whether it is
enabled. **View** shows a skill whole, **Export** saves its `.md`,
**Try** runs one of its examples, and **Use in chat** picks it in the panel. Only a user whose level is
`apply` or `write` adds (from the template or by importing `.md` files), edits and deletes the skills
users added, and enables or disables any skill; the built-in ones cannot be changed or deleted, but can
be exported, added under a new name as your own, and then the built-in one disabled. Every user reads
them and runs one in the panel with `/name` or the **Skills** button. Added skills are at most 64, kept in the store; without one they last until
fit restarts.

### Proposals

The pending proposals: each proposal's **steps**, the members it changes, whether it **checks** (on the
running config), and its **diff** in `.conf`, `.yaml` and `.json`. A user whose level is `apply` or `write`
sees every user's here; others see their own.

**Review and apply…** first opens a dialog with the whole diff, and only its **Apply** sends the request,
with the proposal's revision and the ETag of the config as seen: it makes a new version (source console),
saves it to the store and lists it in **Versions**, then runs the cache purges. If the config changed
meanwhile the apply comes back `412` and the proposal is offered again on the new version, to be reviewed
and confirmed again. **Discard** drops the proposal; the config does not change. Only a user whose level is
`apply` or `write` applies: through the panel's Apply, or, at the write level, `proposal_apply`.

### Audit log

What the assistant did for each user, the latest first: the tools an answer called (arguments redacted and
cut), each proposal applied, refused, offered again or discarded, each pending write confirmed, cancelled or
expired, each Admin API request made, confirmed, cancelled or failed (kind `exec`), the media library files
each user changed on the workbench's pages, and every call an MCP token made,
with the conversation, the skill and how it ended. Filter by user, kind
and conversation, a page at a time; kept in the store within `limits.max_audit_entries` (1000), or until fit
restarts without one.

### MCP

The MCP server at `/mcp` on the console's address: whether it is on, its settings
(`admin.assistant.mcp`: **Serve MCP at /mcp**, the allowed addresses — loopback only when empty — and the
bounds per token, saved with **Save settings** together with the assistant's settings, so a store is needed),
how to connect a client (the Claude Code command and the JSON config, with the console's own address), and the
user's **tokens**. **Make a token** takes a name, a level (`read`, or `propose` for a user whose level is
`propose`, `apply` or `write`), the days it lasts (at most `max_token_days`, 90) and, optionally, the
addresses it may be used from. A token is shown once — fit keeps only its hash — and is revoked on the same page; without a store
tokens last until fit restarts. A user whose level is `apply` or `write` sees and revokes everyone's
tokens. Outside agents call the tools the panel calls, read the config, the schema, the versions and the reference as resources, and use the enabled
skills as prompts; `ask_user` and the page tools are not served. A token's proposals wait on the
**Proposals** page and are applied only there.

### Settings

**Providers**: name, kind, base URL (the vendor's when empty), API version (`azure_openai`), key (write
only, or **Key from an environment variable**), headers (one `Name: value` a line) and models; every provider
has its own **Timeouts and retries** (`connect_timeout`, `first_byte_timeout`, `idle_timeout`, `timeout` and
`retries`). **Test** calls a provider as the editor has it, saved or not: first its model list, then a short
call to one model, each with its time; **Read the provider's list** adds the models it lists. Below are
**Model and parameters** (the default model, its output tokens, temperature and thinking), **Limits**,
**Data sent to models** (whether fit's own log lines and the access log's are sent, the playback sessions'
subjects, the records of sync dry runs and dead letters, and more to redact) and the **Users**' levels.
**Save settings** keeps them with the keys typed in the store, which then takes the place of
`admin.assistant` from the file; without a store nothing can be saved here and keys come from `api_key_env`.

### The chat panel

Every page's top bar has the assistant button (none for a user whose level is `off`), and the panel opens
beside the page. A message goes with **the current page as context** (its module, page and title, the
selection the page declares, and the text selected on it; untick **Send this page as context** to leave it
out) to the default model; the answer streams back, the
Markdown drawn as it comes, each tool call a folded row with its arguments and its result, and an `ask_user`
question a row of buttons whose choice is the call's result. **Stop** ends the answer and keeps what was
made; **Retry** answers the last message again; the panel's head picks, starts or deletes conversations. A
pending proposal shows above the composer, with **Apply** and **Discard**. On the pages there are **Ask AI**
buttons: they pick the skill, fill its inputs, send the thing asked about as the page's selection, write the
question in the user's language and send it at once.

## Tools by group

The registry's groups, in the Functions page's order: Config, Runtime, Roles, Media, Sync, BitTorrent, WebDAV,
Cluster, Logs, Page, Change, Convert and Agent. What each group's tools read is in
[the assistant section of the console guide](../console.md#the-assistant); the groups the newer modules added
are these.

### Sync

The sync role's four read tools, which change no pipeline: pausing, resuming, a new snapshot, the checkpoint
and the dead letters stay the person's, on the [Sync pages](26-sync.md).

| tool | level | what it does |
| --- | --- | --- |
| `sync_pipelines` | `read` | every pipeline's state, last error, counts, throughput, lag and the dead letters it keeps; or one pipeline's whole status with its config as it runs |
| `sync_test` | `read` | a running pipeline's source and sink connections tested, writing no record |
| `sync_dry_run` | `read` | a running pipeline's first records (5, at most 20) through its transforms, from its checkpoint or its start, writing nothing |
| `sync_dead_letters` | `read` | a pipeline's dead letters (20, at most 100, after an ID): the error, where it failed, the attempts and the record |

The records of a dry run and of dead letters are the person's data: each value of their key and rows reaches
the model as its kind only (`(string)`, `(int)`, a map's fields by name) unless
`admin.assistant.data.send_records` is set — the Settings page's **Send the records of sync dry runs and dead
letters as they are, not as kinds**; namespaces, operations, positions and errors always go. On a manager,
`sync_pipelines` and `sync_dead_letters` take `member`. The skill `sync-pipeline` builds a pipeline from a
sentence and finds why one stalls, lags, stops or keeps dead letters; a pipeline's last error and its dead
letters have **Ask AI** buttons that run it.

### BitTorrent

The tools of the [BitTorrent pages](27-bittorrent.md): four read tools and three propose tools, which read the
`bittorrent.client` and `bittorrent.tracker` roles through the Admin API and add steps to the conversation's
proposal, as the media tools do.

| tool | level | what it does |
| --- | --- | --- |
| `bt_torrents` | `read` | the torrents in short (state, why held, error, progress, size, rates, peers, ratio, time left), by state, category and name (50, at most 200), with the alternative rates |
| `bt_torrent` | `read` | a torrent's status, its first 100 files with their priorities, its first 50 peers, and its trackers and web seeds |
| `bt_tracker_stats` | `read` | the tracker's totals and refusals by reason, and the first 50 swarms (the allow-list's, or a public tracker's by info hash) |
| `bt_rss` | `read` | the RSS auto-download's feeds (last poll, result, counts) and rules, and the latest items seen; a feed's URL as scheme, host and last path element |
| `bt_add_propose` | `propose` | a torrent added by magnet link or `.torrent` URL, in a category, paused or sequential |
| `bt_pause_propose` | `propose` | torrents paused, by ID (at most 100) |
| `bt_resume_propose` | `propose` | torrents resumed, by ID (at most 100) |

No passkey reaches the model: a torrent's magnet link is left out, a tracker's URL keeps its scheme, host and
last path element (`https://tracker.example/[redacted]/announce`), a web seed's loses its user and query, and
peers their IDs; no tool reads a user's passkey, which the Tracker page shows to the person. The BitTorrent
steps join the proposal's media steps and are applied with the proposal, after any config change, in order,
through `/bittorrent/torrents`, as the person who applies it, and one that names a torrent removed meanwhile
stops checking. On a manager the read tools take `member`, and `cluster_bittorrent` reads the cluster's own view
([chapter 12](12-cluster.md#bittorrent)). The skills `bittorrent-setup` (the client, its categories, queue and
RSS, a private tracker, publishing and `bt_stream`) and `torrent-troubleshoot` (why a torrent stalls, queues,
errors, gets no peers or does not seed, and why the tracker or a feed refuses) run these tools; a torrent's row,
its page, the tracker's refusals and a feed's error have **Ask AI** buttons that run `torrent-troubleshoot`.

### WebDAV

The [WebDAV page](../webdav.md) shares a directory, or a media library read-only, and shows the running shares
and their locks. The assistant reads them with two read tools and removes a lock through one propose tool:

| tool | level | what it does |
| --- | --- | --- |
| `webdav_shares` | `read` | the directories served now: root, where the locks are kept, the locks held against their bound, the routes serving it, requests by method, bytes up and down, uploads ok and failed, and the 503s of a busy disk |
| `webdav_locks` | `read` | the locks held: root, path, id, depth, scope, the user whose lock it is, its owner and when it ends; by share, paged |
| `webdav_unlock_propose` | `propose` | locks removed, by id, for a client that crashed and left one behind |

A share's settings, its users and its read-only lists are the config's: `config_get` with `routes` reads the
routes whose handler is `webdav`, redacted. A lock's token reaches the model as the lock's `id`, which is what a
removal names; no password hash does. The step joins the proposal with the media and BitTorrent ones and runs
after any config change, in order, through `DELETE /webdav/locks/{token}` as the person who applies it; a lock
that went meanwhile is counted gone. The skill `webdav-setup` sets a share up and finds why a client is refused
or a file is locked; the locks and shares on the WebDAV page have **Ask AI** buttons that run it.

## Key parameters

Only the key parameters; the full table is in [the config reference: Admin API](../reference/config.md#admin-api)
([the Chinese chapter](../reference/config.zh-CN.md)).

| field | default | description |
| --- | --- | --- |
| `providers` | none | the model APIs the assistant may call, each by name; their keys are not written here |
| `default_model` | the first model of the first provider that lists one | the provider and model the chat uses |
| `params` | the defaults | `max_output_tokens` (4096), `temperature` and `thinking` (`off`) |
| `limits` | the defaults | see the table below |
| `data` | the defaults | `send_logs`, `send_access_log`, `send_subjects` and `send_records` (all off by default), and `redact` |
| `users` | none | what each console user may have the assistant do |
| `default_level` | `read` | the level of the users not listed |
| `mcp` | off | the MCP server at `/mcp` on the console's address, on once set (even empty): `allow` (loopback), `max_tokens_per_user` (10), `max_token_days` (90), `max_calls_per_minute` (120), `max_concurrent_calls` (4), `max_request_bytes` (1 MiB), `max_sessions` (4), `session_idle_timeout` (`1h`) |

### `limits`

| field | default | description |
| --- | --- | --- |
| `max_tool_calls` | 16 | the tools an answer may call before the assistant stops it |
| `max_turns` | 40 | the turns a conversation keeps |
| `max_concurrent_chats` | 4 | the answers being made at once, across users |
| `max_tokens_per_day` | 1000000 | the tokens one user's calls may take in a day |
| `max_tool_result_bytes` | 32768 (32 KiB) | the bytes of a tool's result handed to the model |
| `max_stream_bytes` | 8388608 (8 MiB) | the bytes of one model answer as it streams in |
| `max_conversations` | 50 | the conversations kept for each user |
| `max_audit_entries` | 1000 | the audit entries kept |

### Each provider

| field | default | description |
| --- | --- | --- |
| `name` | required | the provider's name, which `default_model` and the Settings page name it by |
| `kind` | required | `anthropic`, `openai`, `openai_responses`, `gemini`, `azure_openai`, `ollama`, `openai_compatible` or `llm_proxy` |
| `base_url` | the vendor's | required for `openai_compatible` and `azure_openai`; not for `llm_proxy` |
| `api_version` | none | the api-version of an `azure_openai` provider's calls, as `2024-10-21`; needed for it, and for no other kind |
| `api_key_env` | none | an environment variable holding the key, read at every call; a key in the store comes first |
| `headers` | none | headers sent with every call (at most 16), as an organization's; not the key's headers, `Host` or the body's framing |
| `connect_timeout` | `10s` | how long a connect, TLS included, may take |
| `first_byte_timeout` | `2m` | how long a call may wait for its answer to begin |
| `idle_timeout` | `1m` | how long a streamed answer may go silent |
| `timeout` | `10m` | the most one call may take, to the end of its answer |
| `retries` | 2 | how often a call is tried again before any of its answer was taken (0 to 5) |
| `models` | none | the models offered from this provider; `context` and whether it calls tools are optional |

## In .conf

The bootstrap file (`admin` is read when fit starts and the console's pages never edit it; the keys are not
in the config, they go to the store from the Settings page or come from `api_key_env`):

```fit
# bootstrap file: admin is read when fit starts; the console's pages never edit it
admin {
	console {
		address 127.0.0.1:2020
		users {
			username ada
			password_hash "$2a$10$sKGBAOOCI4p4WWJcVCuAH.ivT8pNy2DFbs6pd8xmtNEZ/5L1SeLvm"
		}
	}
	assistant {
		providers {
			name claude
			kind anthropic
			api_key_env ANTHROPIC_API_KEY
			models claude-sonnet-5-5 {
				context 200000
			}
		}
		providers {
			name local
			kind ollama
			base_url http://127.0.0.1:11434
			models qwen3:8b
		}
		default_model {
			provider claude
			model claude-sonnet-5-5
		}
		limits {
			max_tool_calls 16
			max_turns 40
		}
		users {
			username ada
			level propose
		}
		mcp {
			allow 127.0.0.1
			max_calls_per_minute 120
		}
	}
}
```

## See also

- [The console and the store: the assistant](../console.md#the-assistant): the providers and keys, the chat
  panel, the proposals, the levels, the skills, the Ask AI buttons, and
  [the MCP server](../console.md#the-mcp-server).
- [The config reference: Admin API](../reference/config.md#admin-api): every field of `admin.assistant`.
- [Login](02-login.md) and [Account](13-account.md): the assistant uses the console's logins and users.
- [Cluster](12-cluster.md): the assistant on a manager and its cluster tools, `cluster_bittorrent` among them.
- [Sync](26-sync.md) and [BitTorrent](27-bittorrent.md), the modules the tools of the newer groups read,
  [WebDAV](../webdav.md) likewise; [sync](../sync.md) and [BitTorrent](../bittorrent.md) for the features
  themselves.
- [LLM roles](25-llm.md): the `llm_proxy` provider.
- [Decision 031](../decisions/031-assistant.md).
- The front end: [app/workbench/web/ai/](../../app/workbench/web/ai/).
