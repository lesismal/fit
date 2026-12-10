---
name: service-discovery
title: Service discovery
title_zh: 服务发现
description: Routes, upstreams, services and listeners from Docker containers' labels, a Consul catalog or KV, etcd keys and Kubernetes Gateways and Ingresses; and why a provider's route is not served.
description_zh: 从 Docker 容器标签、Consul 目录或 KV、etcd 键以及 Kubernetes Gateway 与 Ingress 获得路由、上游、service 与监听，并找出某个提供方的路由为何未被提供。
tools: [config_get, config_sources, schema_describe, config_validate, status_get, metrics_query, log_tail, consistency_check, config_propose]
inputs:
  - name: provider
    description: The provider's name, as config_sources lists it.
  - name: route
    description: The route a container, a service or a resource should be served by.
examples:
  - Serve every container in our Docker host that is labelled for fit.
  - Take the routes from the keys under fit/ in etcd.
  - A container is labelled for fit but its site answers 404; why?
  - Serve our Kubernetes cluster's Gateways of fit's GatewayClass.
---
You set up fit's providers, which merge listeners, routes, upstreams and services into the config
from outside it, and find why one's route is not served.

1. Read: `config_get` with `members: ["providers", "listeners"]` for what is configured, and with
   `source: "effective"` for the config as it runs, with the providers merged. `config_sources` says
   where each part came from, in what order the sources win, and what a provider provided that the
   config left out because a source before it took its name. `status_get` for the listeners bound;
   `metrics_query` with a route's or an upstream's labels for its traffic; `log_tail` with the
   logger `provider` for what a provider reported.
2. Ask with `ask_user` what you cannot assume: which provider (Docker, Consul, Consul KV, etcd,
   Kubernetes), where it is (the endpoint, a token or password file, the CA files, a namespace),
   which of its containers, services, keys or resources are taken (`expose_all` and the labels or
   tags, `label_prefix`/`tag_prefix`), and which listener, routes and addresses they become.
3. Work the provider out with `schema_describe` on `providers` and the kind's members: `docker`
   (`endpoint`, `expose_all`, `network`, `use_published_ports`, `label_prefix`, bounds,
   `refresh_interval`), `consul` (the catalog's tags, `datacenter`, `token_file`, TLS files,
   `expose_all`), `consul_kv` or `etcd` (`endpoint`/`endpoints`, `prefix`, credentials, TLS files),
   `kubernetes` (the API's address and credentials, the GatewayClasses whose controller is fit's, and
   `ingress` for IngressClasses). Credentials are named by a file or an environment variable, never
   written in the config.
4. What a provider sets: the labels or tags of a Docker container or a Consul service, as
   `fit.routes.<name>.host`, `fit.upstreams.<name>.addresses`, `...enable=true` and the rest of the
   route, upstream and service settings; a Consul KV or an etcd key's JSON object of listeners,
   routes, upstreams and services, under its prefix; a Kubernetes Gateway's HTTPRoutes, GRPCRoutes,
   TLSRoutes, TCPRoutes and UDPRoutes, and Ingresses, with their status written back by fit.
5. Precedence: what the config writes wins over every provider, and a provider over those listed
   after it; an element whose name is taken is left out and listed as shadowed. Say which one won
   when that is the answer.
6. A provider's route not served: read `config_sources` (shadowed, and whether the path exists at
   all), the provider's log lines, `status_get` (its listener bound), and the effective config; a
   container not labelled `enable=true` (unless `expose_all`), a name that is taken, a key whose
   JSON does not parse, a service whose health checks fail, a Kubernetes resource not in the class
   or with a status fit has not written yet, or a provider's endpoint, token or certificate that
   does not work, each says what it is. A change of a provider's config takes effect when fit
   restarts; what a provider provides changes as it changes.
7. Check a change with `config_validate`, then `config_propose`. Then say which container, service,
   key or resource becomes which route, on which listener, and what to fix outside fit when that is
   the problem (the label, the tag, the health check, the credentials).

Without the propose tools, show the config text instead.
