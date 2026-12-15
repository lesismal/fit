# 046: Every save waits for the person's confirmation

[English](046-assistant-save-needs-confirmation.md) | [简体中文](046-assistant-save-needs-confirmation.zh-CN.md)

Status: accepted (2026-12-15). Amends [decision 043](043-ai-write-access.md), the assistant's write
level and its confirmation, and [decision 044](044-assistant-admin-exec.md), the Admin API request
tool.

## Context

Decision 043 made confirmation the default but let each console user's `confirm_writes` turn it off,
and the Settings page showed that as **Write without confirmation**; decision 044 applied the same
setting to `admin_exec`'s non-GET requests. The person confirmed (2026-12-15) that a save must always
be confirmed and cannot be turned off: an assistant that saves without asking is one bad argument
away from a broken site, and an off switch hidden in one user's settings is easy to leave on. The
levels, the write tools, exactly-once, the pending writes kept with conversations, the page's own
review and the audit log stay as decisions 043 and 044 set them.

## Decision

1. **Every write waits for the person.** `config_write`, `proposal_apply` and every `admin_exec`
   request other than a `GET` prepare the change and make nothing: the call keeps the write with the
   conversation and ends the turn with the **confirmation card**; nothing is saved or sent until the
   person applies it. `page_save` always opens the page's own review before the page saves. The only
   write tool that runs at once is an `admin_exec` `GET`, which changes nothing and reads a state.
   Cancel, expiry, the `409` of a replay or a concurrent confirm, the `412` of a config that moved
   on, the pending write kept across a restart, and the audit entries are unchanged.

2. **`confirm_writes` is retired.** The field is removed from `config.AssistantUser`, its
   `ConfirmWrites`/`ConfirmsWrites` accessors, the schema, the reference, the templates and the
   Settings page's user list. The Settings page offers only each user's level.

3. **Old configs and stores still load.** A config file's `admin.assistant.users[].confirm_writes` or
   a store's saved settings with it, `true` or `false` (or `null`, which left it out), decode as
   before, are ignored, and produce a deprecation warning at the setting's path; a value that is not
   a boolean or null was refused before and is still refused. No behavior changes with the old value:
   confirmation is always required. The retired name goes in config version 2.

4. **Content and tests move with it.** The tool descriptions and the page-save prompt no longer
   say a write can skip confirmation; the Settings page, schema-zh and generated artifacts lose the
   switch; the tests that asserted a write saved at once with `confirm_writes` off now assert that it
   waits for the person and saves once on the confirm. Decisions 043 and 044 are amended here; their
   other decisions remain.

## Alternatives rejected

- **Keep the switch, default on.** The person asked for confirmation that cannot be turned off; a
  default is one click from being off. An assistant's unattended save is the failure this prevents.
- **Refuse a config or store that still names `confirm_writes`.** Within a schema version a config
  that loaded keeps loading: the retired name is accepted and ignored, with a warning, until the next
  version.
- **A global switch rather than per user.** One setting for everyone still lets a save skip the
  person; the person asked for no switch at all.

## Consequences

- `config.AssistantUser` (and the schema, reference and templates) no longer has `confirm_writes`;
  `assistant/write.go` runs a write at once only for `admin_exec` `GET`, and
  `assistant/pagetools.go` always asks the page to confirm.
- The Settings page has no **Write without confirmation** column or switch; the workbench pages'
  schema descriptions are regenerated in both languages.
- The prompt, the `save-config` skill and the Functions and panel wording drop the "unless
  confirmations are off" clause; the console, tutorial and cluster guides in both languages, and the
  assistant tests for the write level, write confirmation, page save, proposal apply and admin_exec,
  describe one rule: every save waits for the person.
