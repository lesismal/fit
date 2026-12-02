A route's `handler` answers its requests: one of these, named by `module`, with its `params`.

| Module | What it does |
| --- | --- |
| [`fastcgi`](#http-handlers-fastcgi) | A FastCGI application, as PHP-FPM |
| [`forward_proxy`](#http-handlers-forward_proxy) | A forward proxy for HTTP CONNECT |
| [`proxy`](#http-handlers-proxy) | A reverse proxy to an upstream |
| [`respond`](#http-handlers-respond) | A fixed status, fields and body |
| [`static`](#http-handlers-static) | Files from a directory |
| [`sync_ingest`](#http-handlers-sync_ingest) | Records posted into a sync pipeline's `http` source, answered once its sinks have them |
| [`webdav`](#http-handlers-webdav) | A directory served over WebDAV, for Finder, Windows Explorer, davfs2 and rclone to mount and sync |
| [`websockify`](#http-handlers-websockify) | A WebSocket bridged to a TCP service, as for noVNC |
