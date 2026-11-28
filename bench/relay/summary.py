#!/usr/bin/env python3
"""Summarize bench/relay/host.sh's results.txt: medians of A and B per scenario, B's change, and
each metric's range over the rounds. Usage: summary.py results.txt"""
import statistics
import sys
from collections import defaultdict

METRICS = ["ops_per_sec", "mb_per_sec", "p50_us", "p99_us", "p999_us", "cpu_cores", "cpu_us_per_op",
           "cpu_us_per_mb", "peak_rss_mb", "failed"]
runs = defaultdict(lambda: defaultdict(list))
order = []
for line in open(sys.argv[1]):
    kv = dict(f.split("=", 1) for f in line.split() if "=" in f)
    sc, b = kv["scenario"], kv["build"]
    if sc not in order:
        order.append(sc)
    for m in METRICS:
        if m in kv:
            runs[(sc, b)][m].append(float(kv[m]))

print("| Scenario | Metric | A (main) | B (Relay) | Change | A range | B range |")
print("| --- | --- | ---: | ---: | ---: | --- | --- |")
for sc in order:
    a, b = runs[(sc, "A")], runs[(sc, "B")]
    for m in METRICS:
        if m not in a or m not in b:
            continue
        ma, mb = statistics.median(a[m]), statistics.median(b[m])
        if m == "failed" and ma == 0 and mb == 0:
            continue
        if m == "mb_per_sec" and "ops_per_sec" in a:
            continue
        ch = (mb - ma) / ma * 100 if ma else 0.0
        fmt = (lambda v: f"{v:,.0f}") if ma >= 100 else (lambda v: f"{v:.3g}")
        print(f"| {sc} | {m} | {fmt(ma)} | {fmt(mb)} | {ch:+.1f}% | {fmt(min(a[m]))}-{fmt(max(a[m]))} | "
              f"{fmt(min(b[m]))}-{fmt(max(b[m]))} |")
