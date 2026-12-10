# fit development rules

[English](rules.md) | [简体中文](rules.zh-CN.md)

Every change to fit follows these rules. They are what the
[roadmap's design principles](roadmap.md#design-principles) require of the code.

## 1. Never block a worker

1. **Nothing on a fib worker blocks.** No synchronous network or disk I/O, `time.Sleep`, waiting on
   a channel, `Future.Wait`, holding a lock for long, or calling a third-party library that blocks.
2. **Upstream requests go through fib's asynchronous client, `Do(req, callback)`.** No
   `Go().Wait()` and no `net/http.Client` on the request path.
3. **A handler that answers after it returns** takes `c.Retain()` and calls `Release()` once it has
   answered. It uses `OnCancel` to learn that the client left, and cancels the upstream request.
4. **Work that can only block** (disk caching, DNS, ACME, WASM, blocking third-party libraries) runs
   on a bounded pool of its own, with a timeout. Waits between pools go one way only, so that the
   pools cannot deadlock each other.

## 2. Bodies are streamed and bounded

5. **Request bodies are taken with `OnBody` and forwarded as they arrive.** No `c.Body()`,
   `io.ReadAll` or `Request.Body` to gather a whole body. Upstream response bodies are streamed back
   the same way.
6. **The `data` an `OnBody` callback gets is valid only during that call**; copy it to keep it past
   the call. Borrow buffers from fib's bufferpool where possible.
7. **Only a feature that really needs the whole body buffers it, and always with a limit.** Past
   the limit it answers 413 or falls back to passing the body through.
8. **Backpressure is linked.** When one side's pending bytes pass the watermark, `HoldReads` the
   other side, and resume once they drain. No queue or buffer anywhere is unbounded.

## 3. Other protocols alike

9. **WebSocket, gRPC streams, CONNECT and TCP/UDP tunnels are driven by callbacks on both sides**,
   forwarded with `Tunnel` or connection callbacks, with backpressure both ways. They do not block,
   and do not buffer whole streams.

## 4. Timeouts and limits

10. **Every exchange with the outside has timeouts**: connect, first byte, idle and total.
11. **Every resource has a limit**: connections, streams, sessions, header size, body size and
    concurrency. Every limit has a safe default, so a config that sets none is still bounded.

## 5. The hot path

12. **What can be done when the config is compiled is not left to request time.** Middleware
    chains, matchers and fixed headers are built at compile time. Requests only read the immutable
    `Graph`: no global locks, and as few allocations as possible.

## 6. Verification

13. **Every data plane feature has tests** for slow clients, slow upstreams, large bodies and
    connections cut midway, all passing under the race detector. A change that affects throughput
    or memory is compared before and after on the benchmark host, as rule 21 sizes it.
    New code comes with its tests in the same change: CI fails when the module's statement
    coverage falls below the floor set in `.github/workflows/ci.yml`, and the floor is only raised.
    The `bench/` tree, tools run by hand, is not counted.
14. **A new dependency comes with a short decision note in `docs/decisions/`.**

## 7. When fib falls short

15. **What fib cannot do yet is added to fib, not worked around in fit.** Write down what fib should
    add or improve in [docs/fib-api-requests.md](fib-api-requests.md) and its Chinese twin: the
    problem, the evidence, the suggested API and how fit would use it. fit's sessions may then make
    the change in the fib repository themselves, by fib's own standards: tests, the race detector,
    vet and staticcheck for every OS fib builds for, its size and allocation checks, and a
    benchmark before and after for a change on the hot path. The change is pushed to fib's `main`,
    and the request's status records the version; fit then moves to that version (rule 19), never
    to a `replace` directive or a local `go.work` committed in fit, and carries on.
    fib's CI must pass on the commit before fit pushes what depends on it. Meanwhile, work that does
    not depend on it may go ahead; a stopgap in fit must still follow every other rule, and is
    recorded in the progress files with the fib request that will replace it.

## 8. Load testing

16. **Load tests cover Linux only, and the benchmark host's Linux is the reference.** Every load
    test and benchmark result fit goes by comes from the benchmark host. fit is not load tested,
    nor benchmarked, on Windows, macOS or other Unix systems, nor in Docker on Windows or macOS
    (Docker Desktop's VM and bridge network), and results from those are not used.
17. **While the benchmark host is available, load tests run there and nowhere else.** The local
    machine runs only ordinary tests: unit tests, the race detector, vet and the like.
18. **Only when the benchmark host is unavailable** may a load test run elsewhere, and then only
    on another Linux machine, with the machine recorded beside its results; otherwise it waits
    for the host.

## 9. The fib version

19. **During development fit depends on fib by commit hash, not by tag.** Moving to a fib change
    means `go get github.com/lesismal/fib@<commit hash>`, which puts the commit's pseudo-version in
    `go.mod`; fib need not tag a release for it. A tag is used only when the fib version wanted
    already has one.

## 10. Verification sized to the change

Every check costs waiting; each change gets the checks its kind needs, no more.

20. **Tests by reach.** While working, run the race detector on the packages a change touches and
    on those that depend on them: `make test-changed` (`scripts/test-changed.sh`; `test/e2e` comes
    with `cmd/fit`). The full `go test -race ./...` runs once, before a push. A change to docs or
    to tests alone runs no local suite; CI checks it.
21. **Benchmarks by kind.**

    | Change | Benchmark |
    | --- | --- |
    | Docs, tests, the control plane (config, Admin API, certificates, health checks, providers) | none |
    | The data plane off the hot path | none, or micro-benchmarks of the package |
    | The hot path | `bench/ab.sh` with the scenarios and protocols it touches, 10s runs, 3 alternating rounds; micro-benchmarks with `bench/microbench.sh` |
    | A milestone's end | the full harness, every server, and a report |

    In a feature task, this column is left to the separate benchmark tasks (rule 26).

    A micro-benchmark comparison is `bench/microbench.sh` (10 alternating runs on the host,
    benchstat here); a change counts where benchstat says it is significant, and in `bench/ab.sh`
    where its summary says so: past 1% and the spread of the rounds.
22. **Benchmarks do not block work.** `bench/ab.sh` starts on the host and returns; the next work
    goes on while it runs, and its result is read with `bench/ab.sh -report` before the change it
    measures is pushed. A slowdown found then is fixed or recorded before anything builds on it.
23. **Fewer waits on CI and on each other.** A test that fails intermittently is fixed before
    more work is piled on its CI. fib changes are batched into one push, and fit checks its side
    on a branch while fib's CI runs. At most two sessions run full test suites at once, and one
    at a time uses the benchmark host.

## 11. Load test reports

24. **Every report of the full plan says where fit stands and ranks the servers by score.** Besides
    what changed, it has a section, *Where fit stands*, saying where fit places in each workload and
    protocol against the other servers, as the earlier reports do; and the servers ranked by their
    overall score, as `bench/cmd/benchreport -scores` renders it from the plan's results, with
    each workload's score and the change from the previous plan's ranking. Its `tables.md` is
    rendered with `-plan`, so that every table gives its weight and every row its score. The
    scores and weights are benchreport's (`score.go`, and [bench/README.md](../bench/README.md#scores));
    a change to them is made there, and said in the next report, whose ranking is then not
    compared with earlier ones.

## 12. Cleaning up

25. **Every development, test and benchmark run cleans up after itself and frees the space it
    took.** When the work is done (an iteration, a fix, a test or benchmark run, a reproduction),
    remove what it left behind, on this machine and on the benchmark host: build output made for it
    (binaries, test binaries from `go test -c`, `bench/.work`), copies of the tree and git
    worktrees, containers, images and volumes it created, and logs and temporary files no longer
    needed. Caches kept on purpose (Go's build and module caches, the pinned server images) stay,
    but are pruned when they grow. The benchmark host's disk is shared by every session: check its
    free space (`df -h /`) before a large build or run, and never leave it fuller than you found it;
    a full disk stops everyone's builds and runs.

## 13. Feature work and benchmarks

26. **A feature task runs the basic CI tests, not load tests or benchmarks.** A task that develops a
    feature or fixes a bug runs what CI runs: `make test-changed` while working and `go test -race
    ./...` once before a push (rule 20), vet and staticcheck. It runs no load tests, benchmarks, A/B
    comparisons, perf profiles, full benchmark harness runs, or stress and soak runs (high repeat
    counts, long runs under load), neither here nor on the benchmark host. The benchmark host's time
    belongs to the benchmark tasks the maintainer runs separately (HTTPArena and the like); a
    feature task that loads the host wastes it and skews or delays those runs. Where another rule
    asks for a measurement, the feature task leaves it to such a benchmark task and says in its
    report what should be measured. A feature task runs a benchmark only when the user asks for one
    in that task. When its feature needs a benchmark (rule 21), it adds or keeps the feature's row in
    the dev plan's [benchmark status table](dev-plan.md#benchmark-and-optimization-status) (the
    mesh's in [its plan](mesh-dev-plan.md#benchmark-and-optimization-status)), marked not
    benchmarked and not optimized, and names there what should be measured; a benchmark task
    updates the row with what it measured and optimized.

## 14. No run hangs unnoticed

27. **A hung test costs minutes, not hours.** A bug that deadlocks a test must fail the run
   quickly and visibly, never leave it waiting:
   - **Each test binary has a time limit.** Every `go test` run passes an explicit `-timeout` sized
     to what it runs (the whole suite: `-timeout 20m`, as CI uses; a single slow test: a few times
     its usual time), and never `-timeout 0`. When it expires, Go fails the binary with
     `panic: test timed out`, the tests still running and every goroutine's stack, so the hung test
     and where it waits show.
   - **A timeout is a failure like any other**: it is reported, and the test is rerun alone a few
     times (`-run <Test> -count=5 -timeout ...`) to tell a rare hang from a deadlock the change
     brought in.
   - **Whoever waits on a long run watches its progress, not only its end.** The watcher checks
     that the log keeps growing (`go test -v` or `-json` output) and speaks up when it has not grown
     for 15 minutes; then the running processes are looked at (`ps`, and `kill -QUIT <pid>` for a
     goroutine dump of a test binary). Waiting for the end marker alone is not enough.
   - **Tests have their own deadlines.** A test that waits on a connection, a channel or a
     condition sets a read/write deadline, a `select` with a timeout or a context with a deadline,
     so a bug makes it fail rather than hang.

## 15. IP addresses in the repository

28. **Only a private address is written out in full.** Code, docs, comments and test data may
   carry a complete private address — loopback, link-local, `10.0.0.0/8`, `172.16.0.0/12`,
   `192.168.0.0/16`, and the shared/CGNAT range `100.64.0.0/10` — as well as the documentation
   ranges (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `2001:db8::/32`). Test data uses
   placeholders (`1.2.3.4`) or a published test vector, never a host of ours. A public cloud host's
   globally routable address is written as a name (`gpu51`, `bench`) or abbreviated, never in full;
   writing one in full needs the maintainer's approval for that exact address and use first.

## 16. The assistant and its skills keep up with every feature

29. **A feature the assistant can explain or act on ships with its assistant content in the same
    task.** When a task adds or changes a feature people configure or operate, the change also
    carries what the workbench's assistant needs for it, before the push:
    - **The prompt** (`assistant/prompt.go`): the concepts name the feature, and the tool groups say
      what reads it.
    - **Tools** (`assistant/*.go`): read tools for what the feature runs, and a propose tool for
      what a person would otherwise do by hand when it can be a step of a proposal: each with its
      group, level, bounds, redaction and tests, and a read tool that reads the Admin API takes
      `member` on a manager like the others.
    - **A skill** (`assistant/skills/<name>.md`): a whole task for it — setting it up, tuning it,
      finding why it does not work — with its title and description in English and Chinese,
      examples, and only tools the registry has; its name goes in `builtinOrder` and its run in
      `skillRuns`, which the tests refuse without.
    - **The workbench**: the Functions page's group and tool words in English and Chinese
      (`app/workbench/web/ai/functions.js`), the proposal panel for a new kind of step, and **Ask
      AI** buttons where the feature's pages show an error or a state a person asks about, with the
      skill's inputs.
    - **The docs**: the console guide, the feature's own guide and, when it has one, the tutorial
      chapter, in English and Chinese, and the dev plan's and progress files when the iteration
      ends.
    A feature none of this fits — a benchmark, an internal refactor, an fib request — says so in
    its report instead. The assistant's content is part of the feature, not a follow-up: a feature
    that skips it leaves the assistant answering from nothing, which is what I252 had to fix for
    the features added before it.
