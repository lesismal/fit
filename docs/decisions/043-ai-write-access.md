# 043: The assistant's write level, and the person's confirmation

[English](043-ai-write-access.md) | [简体中文](043-ai-write-access.zh-CN.md)

Status: accepted (2026-12-11). Builds on [decision 031](031-assistant.md), the workbench's assistant,
and [decision 039](039-assistant-switch.md), its on/off switch kept in the store. The iteration is
I260 in the [development plan](../dev-plan.md).

Amended by [decision 046](046-assistant-save-needs-confirmation.md): every write waits for the
person, confirmation cannot be turned off, and `confirm_writes` is retired.

## Context

The assistant was read-only where it counted: its levels were `off`, `read`, `edit` (drafts on the
open page, which the person saves), `propose` (proposals) and `apply` (applies proposals), and no
tool it had wrote the config, a version or the store. The person asked (2026-12-11) for the assistant
to edit and save the config's settings, apply proposals and save the open page's draft, with the
panel's confirmation by default, and a per-user setting to turn that confirmation off. The scope was
fixed to those three: saving the config, applying a pending proposal, and saving a page's draft; not
a general file or store writer.

## Decision

1. **A new level, `write`, above `apply`.** It includes every level before it, and is offered on the
   Settings page and in `users[].level` and `default_level`. A tool whose level is `write` is offered
   only to a user whose level reaches it, and every call is checked again against the settings in
   use, so lowering a user's level stops the next call of a chat under way, as before.

2. **Confirmation is the default, per user.** `users[].confirm_writes`, a boolean that is on when
   left out (old settings read it as on), says whether a change the assistant saves at the write
   level waits for the person. The Settings page shows it as **Write without confirmation**, off by
   default, and only for a user whose level is `write`; it changes nothing below `write`. With it on,
   a `config_write` or `proposal_apply` saves nothing as it runs: it ends the answer with a
   **confirmation card**, and the person applies or cancels the change there; `page_save` is
   confirmed by the page's own Save and apply review instead. With it off, the call saves at once.

3. **Three write tools, each the one way to its change.** All are level `write` and grouped under
   `change`:
   - `config_write` takes `config_propose`'s change (`summary`, `members`, `ops`), checks it as
     `fit validate` does and with the Admin API's dry run of the very save it would make, and saves it
     as one new version through the one save path, `PUT /config/text` with `If-Match`; it returns the
     new version, the warnings and the diff. A change that does not check is not saved, and its
     errors name each path.
   - `proposal_apply` applies the conversation's pending proposal through the panel's own Apply path,
     the same core: the revision, ETag and media-tag checks, the config change as one version, then
     the cache purges and the media, BitTorrent and WebDAV steps. Its answer has the version, the
     purges and the media results, or the panel's reason.
   - `page_save` is a page tool (kind `page`): it saves the open page's draft through the page's own
     Save and apply, with the page's review for the person unless their confirmations are off, and
     answers the new version and warnings, or the page's errors. It does nothing when no page edits
     the config or the page has no unsaved changes, and it waits for the person's confirmation as
     long as they take, past the page tools' 30-second bound; ending or stopping the chat still ends
     the wait.

4. **A pending write is a first-class, decided change.** A `config_write` or `proposal_apply` that
   waits for the person is kept with its conversation, so it survives a refresh and a restart: its
   ID, tool, arguments, the config's members it writes, its check, its diff in `.conf`, `.yaml` and
   `.json`, the revision, and the config version and ETag it was checked on. The confirm and cancel
   endpoints name the revision and, to confirm, the ETag the card showed. A confirm saves exactly
   once: one apply at a time, a replay or a concurrent confirm is
   refused `409`, a cancel changes nothing, and a config that moved on is refused `412`; the write
   then expires and the model is told to read the config again and make the change again. The
   conversation's stored write is replaced, never changed in place, so the store's saver and the
   conversation's reader never race it.

5. **Audit and safety.** Every `config_write` and `proposal_apply` is audited with kind `write`, the
   user, the conversation, the tool, the members it wrote, the version and the outcome (`applied`,
   `failed`, `cancelled`, `expired`); `page_save` is a page tool, and its call is recorded as the
   chat's tool call, not as a write entry, because the page makes that save itself. No write tool may
   change `admin` or write a secret: a `[redacted]` value goes back only where the config had it, as
   in a proposal. The arguments are bounded, and the write is made as the person whose level is
   `write`, not as the assistant.

6. **The content ships with it.** The Functions page lists the tools with their words in both
   languages; the system prompt says what each write tool is for, the order to use them in (read,
   check when needed, write once, report the version and warnings, read again when stale) and the
   confirmations; a `save-config` skill makes and saves a change; the console guide has the levels,
   the tools, the card, the setting, the audit and the page-save flow, in both languages. MCP is
   unchanged: a token's level is still at most `propose`, so no write tool is served there, and what
   an outside agent proposes is applied in the workbench by a person.

## Alternatives rejected

- **No confirmation by default.** A model that saves a config change unattended is one bad pointer
  away from a broken site, and the config's ETag only says what it was, not that the change was
  meant. The person asked for the confirmation; it is the default, and the off switch is per user
  and explicit.
- **A separate save API for the assistant.** It would be a second way into the config, beside the
  page's Save and apply and the proposal's apply, and would eventually disagree with `If-Match`, the
  dry run, the purges or the media steps. The write tools take the existing paths.
- **Writes as proposals.** A proposal accumulates steps, is reviewed as a whole and is applied by a
  person; a write is one checked change a person confirms or cancels. Using one for the other would
  make a one-line save a proposal the model must keep adding to, and lose exactly-once.
- **A confirmation toggle per tool.** A user either wants the assistant to save for them or not;
  three switches would be three ways to be surprised.

## Consequences

- `config.AssistantWrite`, in `AssistantLevels` after `apply`; `AssistantUser.confirm_writes`,
  defaulting to on; the enum and reference docs regenerated.
- In the assistant: `KindWrite` and a write's `Prepare`/`Execute`, the `Write` kept with the
  conversation, the `confirm` event ending a turn, `POST /api/m/ai/writes/{id}/confirm` and
  `/cancel`, `config_write`, `proposal_apply` (`applyProposal`, shared with the panel's apply), and
  the page tool `page_save`; the write's `write` audit entry, and the prompt, Functions page, skill
  and guides in both languages.
- The panel draws a pending write as a card with its diff, check and **Apply**/**Cancel**, and the
  answer's made version; the conversation keeps the write across refreshes.
- Tests: the fake provider's six write paths; the apply tests unchanged behind the shared core; the
  page's own save path and its confirmation on and off.
