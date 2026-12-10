The response cache's defaults for every zone: the most memory a zone keeps, how long a response
that names no lifetime of its own stays fresh, and whether the least recently used responses go
when a zone is full. A route's [cache](#http-middleware-cache) middleware may set its own
`max_size` or `default_ttl`; these are what it leaves out, so a config sets them once instead of on
every route. The defaults are 128 MiB, a tenth of the time since a response's `Last-Modified` (at
most a day), and LRU eviction.

With `lru` off, a full zone keeps what it holds: responses that would not fit go to their clients
without being kept, until what is kept expires or is purged. It bounds the memory as the default
does, without dropping what a client may still be answered from.

```json
{
  "cache": {"max_size": 268435456, "default_ttl": "1h", "lru": false},
  "listeners": [{"name": "web", "address": ":8080"}],
  "routes": [
    {"match": {"path": ["/assets/*"]},
     "handler": {"module": "static", "params": {"root": "/srv/assets"}},
     "middleware": [{"module": "cache", "params": {"zone": "assets"}}]}
  ]
}
```
