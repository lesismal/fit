# 039: Turning the assistant on and off from the workbench

[English](039-assistant-switch.md) | [简体中文](039-assistant-switch.zh-CN.md)

Status: accepted (2026-12-10). Builds on [decision 031](031-assistant.md): the assistant, its
settings and its keys. The iteration is I250 in the [development plan](../dev-plan.md#i250-the-assistant-turned-on-and-off-from-the-workbench--done).

## Context

Decision 031 made `admin.assistant` the assistant's on/off switch: without it the console served no
`ai` module, with it the assistant ran, and the whole of `admin` was read when fit started. A person
who wanted the assistant had to put a provider, a default model and a key in the bootstrap config
by hand and restart fit; the panel's own entry told them so. The Settings page could edit the
providers, the keys, the limits and the users' levels, but only once the assistant was already on.
There was no way to turn it on from the web page, or to turn it off without editing the file and
restarting, and nothing could be configured before the first start.

## Decision

1. **The module is always served, the assistant is off by default.** When `admin.console` is set
   and the build links the assistant, the console makes the assistant and serves the `ai` module
   whatever `admin.assistant` says. Left out, the assistant is off: it answers no chat, runs no
   tool, applies no proposal, its MCP server answers 404, and nothing is sent anywhere. Its
   Settings page is served, and that page is where it is set up and turned on.
2. **`admin.assistant.enabled`.** Set, it says whether the assistant answers; left out, setting
   `admin.assistant` still turns it on (a config written before this decision behaves as it did),
   and leaving `admin.assistant` out turns it off. It is the switch when there is no store.
3. **The store keeps the switch.** With `admin.store`, the Settings page's switch is written to the
   assistant's section (`kept.enabled`), and from then on the store's switch comes first, as the
   store's settings do. It takes effect at once: no restart. Without a store the switch cannot be
   kept, the page says so, and the bootstrap file's `enabled` (or the member's absence) decides.
4. **Turning it on needs something to answer with.** At least one provider with a default model;
   the switch refuses with `409` otherwise. Turning it off ends the answers under way, keeping what
   they came to, as a person's Stop does.
5. **One gate for everything.** A user's level is `off` while the assistant is off, so every tool,
   every proposal application and every page that hides the assistant follows the same check; the
   chat answers `403`. The MCP server answers `404`. Provider tests and the settings themselves
   still work while off: they are part of setting it up.
6. **The workbench draws by the state.** `GET /api/workbench` carries `assistant: {enabled, level}`;
   the sidebar's entry, the pages' Ask AI buttons and the chat panel follow it, and the shell
   redraws when it changes. The Global overview gets an **Assistant** block: whether it is on,
   where its settings come from, its providers and default model, the switch and the way to the
   Settings page, hidden in a build without the assistant.
7. **Everything else of `admin` still takes a restart.** `admin.console`, `admin.address`,
   `admin.store` and the rest are read when fit starts; only the assistant's switch and settings
   follow the web page, because the assistant is the one part of `admin` that is a feature of the
   console rather than its address or its credentials.

## Consequences

- A fit that never wanted the assistant now serves its Settings page to console users, who are its
  administrators anyway. Off, it makes no outbound call and holds no provider.
- The Settings page and the Global block say the assistant is off and how to turn it on, instead
  of the old "add `admin.assistant` and restart" instruction.
- A store written before this decision has no `kept.enabled`; it is read as on, as it ran before.
- The assistant's object, its skill list and its audit are loaded even when it is off, so that the
  Settings page is complete; the conversations are still read lazily.
