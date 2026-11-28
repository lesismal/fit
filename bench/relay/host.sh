#!/usr/bin/env bash
# bench/relay/host.sh DIR [ROUNDS] [SCENARIOS...]: the same-run A/B of fit's
# byte relays, on the benchmark host. DIR holds fit-A and fit-B (the two
# builds, linux/amd64), relaybench and fit.json (this directory's). Each
# round runs every scenario against A and B, in turn, the order swapped
# every round; each run gets a fit started for it. CPUs: fit on 0,1,8,9
# (two cores and their SMT siblings, GOMAXPROCS=4), the backends on
# 2,3,10,11, the load on 4-7,12-15. Results go to DIR/results.txt, a line a
# run: round, build, scenario and relaybench's key=value pairs.
#
# Run it alone on the host: /root/akio-bench/quiet.sh run flock -x
# /root/fitbench.lock bench/relay/host.sh DIR (see bench/README.md).
set -u
DIR=$1
ROUNDS=${2:-5}
shift 2 2>/dev/null || shift $#
SCENARIOS=("$@")
if [ ${#SCENARIOS[@]} -eq 0 ]; then
  SCENARIOS=(l4-echo-64 l4-echo-16k l4-download l4-slow ws-echo-64 ws-echo-16k ws-download ws-slow)
fi
DUR=${DUR:-8s}
WARM=${WARM:-2s}
cd "$DIR" || exit 1
OUT=$DIR/results.txt

args() {
  case $1 in
    l4-echo-64) echo "echo -addr 127.0.0.1:7000 -conns 200 -size 64" ;;
    l4-echo-16k) echo "echo -addr 127.0.0.1:7000 -conns 100 -size 16384" ;;
    l4-download) echo "download -addr 127.0.0.1:7002 -conns 16" ;;
    l4-slow) echo "download -addr 127.0.0.1:7002 -conns 200 -rate 2000000" ;;
    ws-echo-64) echo "echo -ws /ws -addr 127.0.0.1:7080 -conns 200 -size 64" ;;
    ws-echo-16k) echo "echo -ws /ws -addr 127.0.0.1:7080 -conns 100 -size 16384" ;;
    ws-download) echo "download -ws /wssource -addr 127.0.0.1:7080 -conns 16" ;;
    ws-slow) echo "download -ws /wssource -addr 127.0.0.1:7080 -conns 200 -rate 2000000" ;;
  esac
}

for port in 7000 7002 7080 9100 9101 9102 9103; do
  if ss -ltn "( sport = :$port )" | grep -q LISTEN; then echo "port $port is in use" >&2; exit 1; fi
done

taskset -c 2,3,10,11 ./relaybench backend -echo 127.0.0.1:9100 -ws 127.0.0.1:9101 -source 127.0.0.1:9102 -wssource 127.0.0.1:9103 &
BACKEND=$!
FIT=
cleanup() {
  [ -n "$FIT" ] && kill "$FIT" 2>/dev/null && wait "$FIT" 2>/dev/null
  kill "$BACKEND" 2>/dev/null
  wait "$BACKEND" 2>/dev/null
}
trap cleanup EXIT
sleep 0.5

for round in $(seq 1 "$ROUNDS"); do
  if [ $((round % 2)) -eq 1 ]; then order="A B"; else order="B A"; fi
  for sc in "${SCENARIOS[@]}"; do
    for v in $order; do
      GOMAXPROCS=4 taskset -c 0,1,8,9 ./fit-$v run -c fit.json >fit-$v.log 2>&1 &
      FIT=$!
      for _ in $(seq 1 100); do
        ss -ltn "( sport = :7080 )" | grep -q LISTEN && break
        sleep 0.05
      done
      sleep 0.5
      line=$(taskset -c 4-7,12-15 ./relaybench $(args "$sc") -duration "$DUR" -warmup "$WARM" -pid "$FIT")
      echo "round=$round build=$v scenario=$sc $line" | tee -a "$OUT"
      kill "$FIT"
      wait "$FIT" 2>/dev/null
      FIT=
      sleep 1
    done
  done
done
echo done >"$DIR/done"
