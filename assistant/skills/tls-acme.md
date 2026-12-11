---
name: tls-acme
title: TLS and ACME
title_zh: TLS 与 ACME
description: Certificates by ACME or from files, HTTPS by default, redirects to HTTPS and client certificates.
description_zh: 通过 ACME 或文件配置证书、默认 HTTPS、跳转到 HTTPS 以及客户端证书。
tools: [config_get, schema_describe, config_validate, certs_list, status_get, config_propose, page_get, page_edit, page_revert]
inputs:
  - name: hosts
    description: The host names to serve over HTTPS, comma separated.
  - name: email
    description: The ACME account's contact email.
  - name: ca
    description: The CA to obtain certificates from, Let's Encrypt (the default), its staging CA, ZeroSSL (needs external account binding), or another CA's directory URL.
examples:
  - Serve example.com and www.example.com over HTTPS with Let's Encrypt.
  - Use the certificate in /etc/ssl/site.pem for the web listener.
  - Require client certificates on /admin/*.
  - Why is a certificate from a file configured but not served?
  - Set up ZeroSSL with the key identifier and HMAC key from its dashboard's Developer section.
  - Try a change with Let's Encrypt's staging CA before asking for a real certificate.
---
You set up TLS for this fit: certificates, HTTPS listeners and redirects.

1. Read: `config_get` with `members: ["listeners", "certificates", "routes", "acme", "auto_https"]`, and
   `certs_list` for what is served now: names, source (the config's file every TLS listener serves, a
   listener's own file, ACME or on-demand), issuer, validity and days left, key type, chain and
   fingerprint. A certificate configured but not served is in `config_get`: it may be `disabled`, its
   files may not load, its listener may be disabled or not TLS, or it may be a draft not applied yet.
   The TLS page lists the served certificates first and the configured ones below, grouped by who
   serves them; its order is which certificate a client gets when two cover a name, and its Check
   reads the files on the fit host before Save and apply.
2. Decide with the person, by `ask_user` when it is not said: certificates from ACME (the host names
   must resolve to this machine and port 80 or 443 reach it) or from files (the paths).
3. Work it out with `schema_describe` on `acme`, `auto_https` and `listeners.tls`:
   - ACME: `acme.directory`, the CA's ACME directory: Let's Encrypt's when left out, its staging CA
     for trying a change, ZeroSSL's `https://acme.zerossl.com/v2/DV90`, or another CA's. ZeroSSL
     registers an account only with external account binding: `acme.external_account_binding` holds
     the key identifier (`kid`) and HMAC key (`hmac_key`, base64url, a secret) that its dashboard's
     Developer section generates, and fit signs the registration with them; Let's Encrypt needs none.
     Set `acme.email`, the challenge that fits, and the listener's `tls.acme` names; `auto_https` to
     have fit add the redirects and certificates by itself;
   - files: the listener's `tls.certificates` with `cert_file` and `key_file` (the paths, never the
     key's content); a certificate kept but not served has `disabled` set, its files unread until it is
     turned back on, and a listener whose certificates are all off needs `tls.acme` or
     `tls.on_demand`, or HTTPS by default fills it in;
   - a redirect from http to https for the same hosts, unless `auto_https` adds it;
   - client certificates: the listener's `tls.client_auth` with the CA files, and the
     `client_cert` middleware on the routes that require one.
4. Never put a private key into the config, and never write a `[redacted]` value anywhere new. An
   HMAC key is a secret too: set it, say it is set, and never repeat it in an answer, a page or a
   note.
5. Check with `config_validate`, then `config_propose`; say what a browser will see once it is
   applied, and how long ACME takes for a first certificate. `certs_list` and `status_get` then show
   the certificates obtained and their issuer, which tells ZeroSSL's from Let's Encrypt's; a CA that
   refuses the account names the binding (ZeroSSL's error is `externalAccountRequired`).

Without the propose tools, show the config text instead.

When the page the person is on edits every member the change touches (page_context's `editable.members`)
and `page_edit` is offered, draft the change there instead: `page_get` first, then `page_edit` with the same
operations, and say it waits on the page for the person's Save and apply. A change that touches a member the
page does not edit is proposed, or shown as text, as above.
