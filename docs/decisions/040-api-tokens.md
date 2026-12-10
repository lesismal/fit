# 040: API tokens for the Admin API and the cluster API, managed on the workbench

[English](040-api-tokens.md) | [简体中文](040-api-tokens.zh-CN.md)

Status: accepted (2026-12-10). Builds on [decision 005](005-admin-api.md), the Admin API and its
`token_file`, and [decision 027](027-console-and-store.md), the console and the store. The
iteration is I251 in the [development plan](../dev-plan.md#i251-api-tokens-for-the-admin-api-and-the-cluster-api-managed-in-the-workbench--done).

## Context

The Admin API had one credential: `admin.token_file`, a file whose whole content every request had
to carry as `Authorization: Bearer`. It was read when fit started, so a new token meant editing the
file and restarting; every program that used the API shared that one token; a token could not
expire, be named, be revoked, or say where it was last used. The cluster management API is served
by the same Admin API under `/cluster/` (`admin.cluster`), and a member's `admin_api` credentials
are this token too, so the gap covered both: `fit cluster`, a manager's automation, and the
credentials a manager stores for its members all needed a token that could be made, listed and
taken away without a restart. The person asked (2026-12-10) for API access by token, and for the
tokens to be managed on the console's pages.

## Decision

1. **Named API tokens, kept by their hashes.** A token is `fitad1.`, a 16-hex-digit ID, a dot, and
   32 random bytes in unpadded base64url. The store keeps the SHA-256 of the whole token, never the
   token, beside the token's name, note, creation and expiry: the secret is shown once, when the
   token is made, as a link token's is. The format's prefix is its own, so a link token, an
   enrollment token or a password is never an API token.
2. **The store keeps them, in a section of their own.** They are kept in the store's `api_tokens`
   section, a versioned JSON object, so that they are sealed with the config and go with it in a
   backup; `admin.store` is required for a manager already. Without a store they live in memory
   for the life of the process, and the Account page says that a token made there will not
   survive a restart. They are not written in the config: `GET /config` would return them (their
   hashes, still), and the config is not where fit keeps credentials.
3. **Accepted beside `token_file`'s.** A request is valid if it carries the `token_file` token or
   one of the API tokens. While the API has any of the two, every request must carry one; with
   neither, the API is loopback-only as before. Nothing new turns authentication on: making the
   first token does, and revoking the last (or restarting without a store) returns the API to its
   open loopback state. `admin.address` off loopback still needs `token_file` and TLS (005), so a
   fresh start is never open off loopback, and a manager that wants only issued tokens starts
   with the file's token until the issued one works.
4. **Managed on the Account page and through the Admin API.** `GET`, `POST`, `PATCH` and `DELETE`
   on `/api-tokens` are the Admin API's endpoints; the console serves the same endpoints to its
   pages under `/api/m/admin/api-tokens`, behind its logins, and the workbench's **Account → API
   tokens** page issues a token (shown once, with a copy button), lists them with their expiry and
   last use, changes an expiry and revokes one. On a manager with roles, the console's gate already
   lets only a cluster-wide admin change the manager's own config and credentials, so only such a
   user manages its tokens.
5. **Effective at the next request.** A revocation refuses the token immediately; an expiry in the
   past does too; a new token works at once. The check is a map lookup on the token's SHA-256 in a
   snapshot that is replaced, never changed, so no lock is taken on the API's request path. The last
   use is kept in memory per token (the second, and the address), and the page shows it as the link
   tokens' page does.
6. **One kind of credential for both APIs.** The Admin API and the cluster management API under
   `/cluster/` are one server, so a token for one is a token for the other: a token is a
   cluster-wide administrator's credential, as the `token_file` token is, and the audit log records
   what it does under `Admin API`. The page says so. A member's `admin.api` credentials may be one
   of the tokens the member issues, so a manager can be given a member's token without copying the
   member's file.
7. **Bounded.** At most 256 tokens; a name of 1 to 64 characters without control characters; a note
   of up to 1024 bytes; an expiry by `expires_at` or by `ttl` (`720h`, `30d`), never in the past. A
   change is written to the store before it takes effect, and a store that refuses it changes
   nothing.

## Consequences

- Creating a token on an API that was open makes every request ask for one, including `curl` on
  the loopback address; the Account page says so, and revoking the last token (or a restart without
  a store) returns it to open. A fit that only ever used `token_file` is unchanged.
- The whole store is sealed again on each token change, as on a config change; a token's issue or
  revocation is a control-plane write, not a request-path one.
- The hashes in a copied store cannot be used as tokens, and a token's ID, which the pages list, is
  not a secret; the secret exists only in the answer that made it.
- The tokens are in the store, not the config, so a manager's templates, exports and cluster
  sync never carry them; a new fit starts without tokens.
