How certificates are obtained and renewed with ACME, for HTTPS by default and for the names a
listener's `tls.acme` lists: the CA's directory — Let's Encrypt's by default, or its staging CA, or
ZeroSSL's `https://acme.zerossl.com/v2/DV90`, or any other CA's — the account's email, the external
account binding a CA that asks for one wants at registration (`external_account_binding`: ZeroSSL
asks for a key identifier and HMAC key from its account page; Let's Encrypt does not), where accounts
and certificates are kept (a directory, or Redis, etcd or Consul for instances on several hosts,
`shared_storage`), the challenges answered (HTTP-01 and TLS-ALPN-01), and `on_demand`, which says
whom to ask before a certificate is obtained during a handshake. Read when fit starts. The workbench's
ACME page offers Let's Encrypt's directory (left out, the default) and ZeroSSL's as presets, and writes
ZeroSSL's binding; another CA's URL, Let's Encrypt's staging CA's included, is typed in `acme.directory`.

```json
{
  "acme": {
    "email": "ops@example.com",
    "directory": "https://acme-staging-v02.api.letsencrypt.org/directory",
    "storage": "/var/lib/fit",
    "on_demand": {"ask": "http://localhost:5555/allowed"}
  },
  "listeners": [{"name": "https", "address": ":443", "tls": {"on_demand": true}}],
  "routes": [{"handler": {"module": "respond", "params": {"body": "hello"}}}]
}
```
