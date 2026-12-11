# 045: The ACME page's CAs, and ZeroSSL's external account binding

[English](045-acme-ca-presets.md) | [简体中文](045-acme-ca-presets.zh-CN.md)

Status: accepted (2026-12-11). Builds on [decision 007](007-acme-client.md), fit's own ACME client
on `golang.org/x/crypto/acme`.

## Context

fit obtains certificates with ACME from the CA its `acme.directory` names, Let's Encrypt's when left
out; the field held any directory URL, and the workbench's ACME page rendered it as a text field
among the member's others. The person asked (2026-12-11) for the page to offer the CA as a choice —
Let's Encrypt or ZeroSSL — filling that CA's defaults on selection, while still allowing a CA of
their own.

ZeroSSL's ACME service refuses an account registration without external account binding (RFC 8555,
section 7.3.4): its dashboard's Developer section gives a key identifier and an HMAC key, and the
registration must carry them, signed with the key. fit had no such setting, so choosing ZeroSSL
would have failed at the first certificate.

## Decision

1. **Three named directories, as config constants.** `ACMEDirectoryLetsEncrypt`,
   `ACMEDirectoryLetsEncryptStaging` and `ACMEDirectoryZeroSSL`; `DefaultACMEDirectory` is Let's
   Encrypt's. The workbench mirrors them in its page (a Go test compares the two), and the reference
   names them. Any other CA's directory URL is still just `acme.directory`.

2. **`acme.external_account_binding`, both or neither.** `kid` and `hmac_key`, the CA's key
   identifier and HMAC key, base64url as the CAs write it; the key is decoded with or without
   padding (a standard base64 one too) when the account is registered, and a value that is not
   fails `config.Validate` at `acme.external_account_binding.hmac_key`. It is a secret: the
   assistant's redactor hides it by its name, and the workbench's form shows a secret field masked.
   Let's Encrypt needs none, and fit sends the binding only to a CA whose config sets it.

3. **The registration carries it.** `tlsmgr` puts `acme.ExternalAccountBinding{KID, Key}` on the
   account registration `x/crypto/acme` signs; an account already registered is not registered
   again, and its key and the binding are not re-read. A CA that requires it refuses a registration
   without it (Pebble's `externalAccountRequired`), which the log and the assistant's answer name.

4. **The page picks the CA.** The ACME page starts with the certificate authority: Let's Encrypt
   (the default, its directory left out), ZeroSSL, or a custom directory typed in `acme.directory`,
   which stays editable and is where another CA's URL, Let's Encrypt's staging CA's included, goes. ZeroSSL sets `external_account_binding` and points at the
   Developer section that generates its values; the rest of the page is the member's fields, and
   the page's Ask AI asks the `tls-acme` skill, which knows the presets and the binding.

## Consequences

ZeroSSL is usable from the page, and so is any other CA with EAB, with its URL and keys written by
hand. fit does not obtain the EAB values itself (ZeroSSL's API can generate them, but that would
need the account's API key and another network client), and it does not retry a refused registration
differently: it fails, logs it, and the next attempt waits as any failure does.
