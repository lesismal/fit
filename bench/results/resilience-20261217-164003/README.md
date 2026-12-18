# Superseded

This run's h2c results are invalid. The server configs listened for h2c on
18081 because the host's 8081 was held by `strata.py serve`, but the fitbench
binary used for this run still attacked 8081, so those attacks hit strata
rather than the bench servers. Its H1 and WebSocket results also predate the
tuned server configs.

Use [`../resilience-final/report.md`](../resilience-final/report.md) for the
corrected run and the current configs. `results.json` and `results-merged.json`
here are kept only as the earlier raw record.
