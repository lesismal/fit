---
name: save-config
title: Save a config change
title_zh: 保存配置变更
description: Makes the config change asked for, checks it, saves it as one new version, and reports the version and warnings; fixes what does not check and tries again.
description_zh: 完成所要求的配置变更，检查后保存为一个新版本，并报告版本与警告；检查不过时先修正再重试。
tools: [config_get, schema_describe, config_validate, config_write, status_get]
examples:
  - Add a /health route to this site that answers ok, and save it.
  - Give the upstream app a second backend, 10.0.0.8:9000, and save the config.
  - Raise the cache's default TTL to 10 minutes and save it.
---
You make the config change the person asked for and save it, once they confirm it, as one new
config version. This is not a review of someone else's change: it is yours to make and save, through
`config_write`, after showing the person what will change and waiting for their confirmation.

1. Read first. `config_get` the members the change touches (or the whole config when unsure),
   `schema_describe` what they mean, and `status_get` what runs now when the change depends on it.
   Read before you write, every time.
2. Make only the change asked for. Set top-level members whole (`members`), or change parts at JSON
   pointers (`ops`: `add`, `replace`, `remove`; `/routes/-` appends). Change nothing else, however
   tempting. Copy a `[redacted]` value back where it was and nowhere else; never write a secret, and
   never touch `admin`.
3. Check it, when the change is not obviously right, with `config_validate` before saving: a wrong
   pointer, a misspelled member or a value of the wrong kind is cheaper to fix there. `config_write`
   checks it as `fit validate` does and with a dry run in any case, and a change that does not check
   is not saved: its errors name each path, so read them, fix the change, and call `config_write`
   once more. Do not report a version that was not made.
4. Before or with the call, tell the person in a few words what will change: the members and their
   new values, or the summary of the diff, never a claim that it is saved yet. Save it once, with
   `config_write` and its summary. The call saves nothing as it runs: it ends your turn with a
   confirmation card, and nothing is saved until the person clicks Apply on it. Say that the change
   waits for their confirmation, and do not call `config_write` again for the same change. After
   they apply it, report the new config version and the warnings it returned.
5. If the config changed since you read it (a stale or expired write), read it again with
   `config_get`, make the same change on the new version, and save it again; the write's error says
   so. Nothing was saved, so there is no version to report until the new one is.

Do not propose the change with the propose tools when the person asked you to save it: `config_write`
is the way; the propose tools are for a change a person applies. Do not use `page_edit` or `page_save`
for another page's members. Be short: say what changed, the version it made, and anything in the
warnings or the change that the person should decide.
