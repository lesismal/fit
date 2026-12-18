# Tuned default round on gpu51, 2026-12-18

The default fitbench round with the resilience limits and the h2c/vendor
changes. `results.json` is the main run; it had Traefik fail to bind 8444 and
was taken before Caddy's request deadlines were scoped to the two resilience
paths. `caddy-results.json`, `traefik-results.json` and
`fit-final-results.json` are the separate reruns with the final configs
(fit's after its chunk/range/HTTP/2 limits and fib update). `fit-results.json`
is the earlier fit run with a 32-stream cap, kept for the comparison.
`fit-final-results.json` and `results-merged.json` replace those servers'
entries; `report.md` is rendered from `results-merged.json`.

h2c is on 18081 in this run because 8081 is held by the host's LLM service;
fitbench and the configs were rebuilt/remapped together. The earlier round is
`../run-20261217-135401/` (Traefik from `../run-20261217-143633/`).

Compared with that round the tuned config is within about 5%: nginx and
Traefik are within about 2–3%, Caddy's fixed-h2c case is about 3.4% lower and
Envoy's proxy-h2 about 4.7% lower. fit's HTTP/1.1, h3 and proxy cases are within
about 3%; after the fib update its fixed/static HTTP/2 cases are about 4–6%
lower. The other Envoy table entries are within about 3% or better.
