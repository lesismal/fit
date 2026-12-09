A host is a name fit serves beyond those its [routes](#routes) match: a registry of the names fit
is configured for. [HTTPS by default](#https-by-default) obtains a certificate for it, as it does
for a route's `match.host`, and `listeners` says which listeners it belongs to (every one when left
out). A host serves no requests of its own: a route that matches the name is what answers them.
The console's Host page lists it with the names the routes, listeners and services already serve.

A name is written as a route's `match.host` is: exact, or with a leading `*.` wildcard for one
label or `**.` for one label or more. Names are compared ignoring case, so a name is listed once.
`note` is free text for whoever reads the config and the console.

```json
{
  "hosts": [
    {"name": "example.com", "note": "the main site"},
    {"name": "*.example.com", "listeners": ["web"], "note": "customers"}
  ],
  "listeners": [{"name": "web", "address": ":443", "tls": {}}],
  "routes": [{"match": {"host": ["example.com"]}, "handler": {"module": "respond", "params": {"body": "hello"}}}]
}
```
