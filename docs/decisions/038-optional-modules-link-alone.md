# 038: A module's code links only with the module

[English](038-optional-modules-link-alone.md) | [简体中文](038-optional-modules-link-alone.zh-CN.md)

Status: proposed (2026-12-02), pending the user's review. The plan is I244 in the
[development plan](../dev-plan.md#i244-a-modules-code-links-only-with-the-module--done).

## Context

Every module of fit is a package that registers itself in its `init`, and a `main` package (or
`fit build -with/-without`) picks the modules it imports. But package `cli`, and through it package
`admin`, imported the BitTorrent client and tracker, sync, the media library, media_auth, the
streaming channels, the vod, websockify and mediatokens handlers, the cache middleware and the
assistant directly, for their Admin API endpoints, metrics, console wiring and `fit bt`,
`fit sync` and `fit media-token`. A `main` that imports only `handler/static` and `handler/proxy`
still linked all of them: 39 MB against 56 MB with everything.

## Decision

1. **`cli` and `admin` import no optional package.** The optional packages are what
   `modules/standard`, `app/standard` and `provider/standard` import, and the packages under them,
   but `app`, the framework of roles; and the assistant. `cli`'s `TestNoOptionalDeps` checks it
   with `go list -deps`.
2. **A module's package adds to fit what it needs, from its own package**, through registries in
   package `module` that import nothing optional:
   - `module.RegisterAdmin`: Admin API endpoints and metrics. An endpoint's `Serve` gets a
     `module.AdminHost` (the engine, the body limit, the running config, the API's shutdown, the
     audit log), so that it needs nothing of package `admin`.
   - `module.RegisterCommand`: a subcommand of `fit`, listed in `fit help`.
   - `module.RegisterConfigCheck`: a check `fit validate` runs.
   - `module.RegisterDriftCheck`: differences `GET /config/check` lists between a module's state
     and the running config, as the cache zones a route uses and none holds.
   - `module.AdminEndpoint.Console` and `module.RegisterConsole`: what a module serves on the
     console's own connection (a stream, an upload) and the origins its pages need.
   - `module.RegisterAssistant`: the console's assistant, registered by `assistant/attach`, which
     `app/standard` imports.
   - `module.RegisterConsolePages`: the workbench's pages, registered by `app/workbench`, which
     `app/standard` imports; a console in a build without them is refused.
   - `cli.RegisterRunHook`: what a package starts in `fit run` beside the Admin API, as the
     manager of other fits and a member's link to one, registered by `cluster/clustercli` (which
     also registers `fit cluster`), which `app/standard` imports.
3. **What endpoints and commands share is in packages that link nothing optional**:
   `module/adminapi` (JSON answers and errors, bodies within `max_config_bytes`, the console's
   user) and `cli/adminclient` (the `-c`, `-timeout`, TLS and `-json` flags, the config the Admin
   API's address and token are read from, the client).
4. **Only the structure changes.** Registration runs once, in `init`; the registries are read when
   the Admin API starts, when `/metrics` is scraped, and when the command line starts. No request
   of fit's data path goes through them. Endpoints, answers, commands, flags and metric names stay
   as they were when the module is built in.

## Consequences

- A fit without a module answers its Admin API paths 404 and does not know its command (`fit:
  unknown command`), as the workbench already hides the pages of what a build lacks.
- `GET /node` lists the capability each package registers (as `webdav` already did), and
  `GET /metrics` writes the families of registered packages in the order of their capabilities.
- Moving code changes where functions are placed in the binary; an A/B of HttpArena HTTP/1 against
  the commit before is the one measurement this asks for, left to a benchmark task.
