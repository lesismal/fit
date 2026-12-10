Certificates from files that every TLS listener serves, in addition to its own: a client is given
the first whose names match, the listener's own certificates first, then these. They serve the
listeners [HTTPS by default](#https-by-default) makes too, so a config that writes no listeners can
still serve a certificate from a file. A certificate may be turned off (`disabled`), kept in the
config and not served; a listener whose own certificates are all off needs these, `tls.acme` or
`tls.on_demand`. The workbench's certificates page manages them, with Add, Edit, Delete and an on/off
switch for each.

```json
{
  "certificates": [{"cert_file": "/etc/fit/shared.pem", "key_file": "/etc/fit/shared.key"}],
  "listeners": [{"name": "web", "address": ":443", "tls": {}}],
  "routes": [{"match": {"host": ["example.com"]}, "handler": {"module": "respond", "params": {"body": "hello"}}}]
}
```
