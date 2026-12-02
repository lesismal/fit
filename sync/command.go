package fitsync

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/lesismal/fit/cli/adminclient"
	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/logs"
	"github.com/lesismal/fit/module"
)

// fit sync: a pipeline of the config run on its own (fit sync run), and a
// running fit's pipelines seen and steered through its Admin API, added
// to fit's command line with module.RegisterCommand.

func init() {
	module.RegisterCommand(module.Command{
		Name: "sync",
		Help: `run one pipeline of the config's sync on its own, as a job
with --once, without serving anything else (fit sync run
[-c config]... [--once] <pipeline>); and a running fit's
pipelines, through its Admin API: status, pause, resume,
snapshot, checkpoint, test and dry-run`,
		Run: runSync,
	})
}

const syncUsage = `Usage:

	fit sync run [-c config]... [--once] <pipeline>

Runs one pipeline of the config's sync, on its own, without serving the
config's listeners or anything else, until it ends or SIGINT or SIGTERM
stops it, its checkpoint saved. --once runs it as a job (mode once) even
when the config says stream: its source is read to its end, a snapshot in
chunks where the source splits one, and the command exits. A job that
finished before starts anew; one interrupted goes on from its checkpoint.
A schedule is not waited for. The log goes to stderr, and the job's
progress to stdout at its end.

Exits 0 when every record was written; 3 when the job ended but records
failed (on_error skip or dead_letter), their count on stderr; 1 when the
pipeline stopped (on_error stop, a source failing past retry.max_attempts)
or was interrupted while a job; 2 when used wrongly.
`

// syncFailedExit is fit sync run's exit code when records failed.
const syncFailedExit = 3

func runSync(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, syncAdminUsage)
		return 2
	}
	switch args[0] {
	case "run":
	case "status", "pause", "resume", "snapshot", "checkpoint", "test", "dry-run", "dead-letters":
		return syncAdmin(args[0], args[1:], stdout, stderr)
	case "-h", "-help", "--help", "help":
		fmt.Fprint(stdout, syncAdminUsage)
		return 0
	default:
		fmt.Fprintf(stderr, "fit sync: unknown command %q\n\n%s", args[0], syncAdminUsage)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return syncRun(ctx, args[1:], stdout, stderr)
}

// syncRun is fit sync run, until ctx ends.
func syncRun(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("sync run", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, syncUsage); flags.PrintDefaults() }
	var cfgPaths adminclient.ConfigPaths
	flags.Var(&cfgPaths, "c", fmt.Sprintf(adminclient.ConfigFlagUsage, "take the pipeline from"))
	once := flags.Bool("once", false, "run the pipeline as a job, to its source's end, and exit")
	var names []string
	for rest := args; ; {
		if err := flags.Parse(rest); err != nil {
			return 2
		}
		if flags.NArg() == 0 {
			break
		}
		names = append(names, flags.Arg(0))
		rest = flags.Args()[1:]
	}
	if len(names) != 1 {
		fmt.Fprintf(stderr, "fit sync run: name one pipeline, not %d\n", len(names))
		return 2
	}
	name := names[0]
	paths := cfgPaths.OrDefault()
	file := strings.Join(paths, ", ")
	set, _, err := adminclient.LoadSet(paths)
	var c *config.Config
	if err == nil {
		c, err = config.Load(set.JSON)
		err = set.MapErrors(err)
	}
	if err != nil {
		adminclient.PrintConfigError(stderr, "fit sync run", file, err)
		return 1
	}
	if c.Sync == nil {
		fmt.Fprintf(stderr, "fit sync run: %s has no sync\n", file)
		return 1
	}
	s := *c.Sync
	s.Pipelines = append([]config.SyncPipeline(nil), s.Pipelines...)
	for i := range s.Pipelines {
		if p := &s.Pipelines[i]; p.Name == name && *once && !p.Once() {
			p.Mode, p.Job = config.SyncOnce, nil
		}
	}
	root, err := logs.New(nil, stderr, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "fit sync run: %v\n", err)
		return 1
	}
	defer root.Close()
	started := time.Now()
	attempts := 0
	for _, p := range s.Pipelines {
		if p.Name == name {
			attempts = p.Attempts()
		}
	}
	st, err := RunPipeline(ctx, &s, name, Options{Log: root.Logger(config.LoggerSync), SourceAttempts: attempts, LLMProxy: llmProxyAPI(c)})
	if err != nil {
		adminclient.PrintConfigError(stderr, "fit sync run", file, set.MapErrors(err))
		return 1
	}
	took := time.Since(started).Round(time.Millisecond)
	if j := st.Job; j != nil {
		chunks := ""
		if len(j.Chunks) > 0 {
			chunks = fmt.Sprintf(", %d of %d chunks", j.ChunksDone, len(j.Chunks))
		}
		fmt.Fprintf(stdout, "pipeline %s: %s: %d read, %d written, %d failed%s, in %s\n", name, st.State, j.Read, j.Written, j.Failed, chunks, took)
	} else {
		fmt.Fprintf(stdout, "pipeline %s: %s, in %s\n", name, st.State, took)
	}
	switch {
	case st.State == "stopped":
		fmt.Fprintf(stderr, "fit sync run: pipeline %s stopped: %s\n", name, st.Err)
		return 1
	case st.State == "finished" && st.Job != nil && st.Job.Failed > 0:
		fmt.Fprintf(stderr, "fit sync run: %d records failed\n", st.Job.Failed)
		return syncFailedExit
	case st.State == "finished" || st.Job == nil:
		return 0
	}
	fmt.Fprintf(stderr, "fit sync run: the job was interrupted; run it again to go on from its checkpoint\n")
	return 1
}

const syncAdminUsage = `Usage: fit sync <command> [flags] [<pipeline>]

Run one pipeline on its own:

	fit sync run [-c config]... [--once] <pipeline>     (fit sync run -h)

See and steer the pipelines of a running fit, through its Admin API:

	fit sync status [<pipeline>]           every pipeline's state, or one's in full
	fit sync pause <pipeline>              hold its source; what it read is written
	fit sync resume <pipeline>             let it go on; one stopped on an error
	                                       starts again from its checkpoint
	fit sync snapshot [-confirm] <pipeline>
	                                       read its source again from the start
	fit sync checkpoint <pipeline>         show its checkpoint
	fit sync checkpoint -set JSON [-confirm] <pipeline>
	fit sync checkpoint -reset [-confirm] <pipeline>
	                                       set it, or remove it, and restart the
	                                       pipeline from there
	fit sync test <pipeline>               test its connectors' connections
	fit sync dry-run [-limit N] [-wait D] [-from-start] <pipeline>
	                                       read its first records through its
	                                       transforms, writing nothing
	fit sync dead-letters [-after ID] [-limit N] <pipeline>
	                                       list the dead letters its dead_letters
	                                       sink keeps
	fit sync dead-letters -replay [-all] <pipeline> [ID...]
	                                       write them, or every one, to the
	                                       sinks they failed at again, and drop
	                                       those written; the pipeline stops
	                                       meanwhile and starts again after
	fit sync dead-letters -drop [-all] <pipeline> [ID...]
	                                       drop them, or every one

A change of the checkpoint that would skip or replay records is refused
without -confirm. Every command takes -c, the bootstrap config whose admin
says where the Admin API is, -timeout, -json and the TLS flags of fit check.
Exits 1 when the Admin API refuses, or a connection test fails.
`

// syncAdmin runs the fit sync commands that go through the Admin API.
func syncAdmin(cmd string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sync "+cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, syncAdminUsage) }
	f := adminclient.AddFlags(fs, "fit sync", 90*time.Second)
	confirm, set, reset, limit, wait, fromStart := new(bool), new(string), new(bool), new(int), new(time.Duration), new(bool)
	after, replay, drop, all := new(uint64), new(bool), new(bool), new(bool)
	switch cmd {
	case "snapshot":
		fs.BoolVar(confirm, "confirm", false, "read the source again although the sinks have its records")
	case "checkpoint":
		fs.BoolVar(confirm, "confirm", false, "set or reset the checkpoint although that skips or replays records")
		fs.StringVar(set, "set", "", "the position to set, JSON in the source's own form, as fit sync checkpoint shows it")
		fs.BoolVar(reset, "reset", false, "remove the checkpoint: the source starts where its params say")
	case "dry-run":
		fs.IntVar(limit, "limit", 0, fmt.Sprintf("how many source records to read (%d when 0, at most %d)", DefaultDryRunRecords, MaxDryRunRecords))
		fs.DurationVar(wait, "wait", 0, fmt.Sprintf("how long to wait for them (%s when 0, at most %s)", DefaultDryRunTimeout, MaxDryRunTimeout))
		fs.BoolVar(fromStart, "from-start", false, "read from where the source starts, not from the checkpoint")
	case "dead-letters":
		fs.Uint64Var(after, "after", 0, "list the dead letters after this id")
		fs.IntVar(limit, "limit", 0, fmt.Sprintf("how many to list (%d when 0, at most %d)", DefaultDeadLetterPage, MaxDeadLetterPage))
		fs.BoolVar(replay, "replay", false, "replay the dead letters named, or every one with -all")
		fs.BoolVar(drop, "drop", false, "drop the dead letters named, or every one with -all")
		fs.BoolVar(all, "all", false, "with -replay or -drop, every dead letter")
	}
	names, ok := adminclient.ParseArgs(fs, args)
	if !ok {
		return 2
	}
	var ids []uint64
	if cmd == "dead-letters" && len(names) > 1 {
		for _, a := range names[1:] {
			id, err := strconv.ParseUint(a, 10, 64)
			if err != nil {
				fmt.Fprintf(stderr, "fit sync dead-letters: %q is not a dead letter's id\n", a)
				return 2
			}
			ids = append(ids, id)
		}
		names = names[:1]
	}
	switch {
	case *replay && *drop:
		fmt.Fprintf(stderr, "fit sync dead-letters: give -replay or -drop, not both\n")
		return 2
	case (*replay || *drop) && *all == (len(ids) > 0):
		fmt.Fprintf(stderr, "fit sync dead-letters: name the dead letters by their ids, or give -all\n")
		return 2
	case !*replay && !*drop && (*all || len(ids) > 0):
		fmt.Fprintf(stderr, "fit sync dead-letters: ids and -all go with -replay or -drop\n")
		return 2
	case len(names) > 1, len(names) == 0 && cmd != "status":
		fmt.Fprintf(stderr, "fit sync %s: name one pipeline\n", cmd)
		return 2
	case *set != "" && *reset:
		fmt.Fprintf(stderr, "fit sync checkpoint: give -set or -reset, not both\n")
		return 2
	case *set != "" && !json.Valid([]byte(*set)):
		fmt.Fprintf(stderr, "fit sync checkpoint: -set %s is not JSON\n", *set)
		return 2
	}
	api, ok := f.Connect(stderr, "fit sync")
	if !ok {
		return 2
	}
	defer api.Close()
	path := "/sync/pipelines"
	if len(names) == 1 {
		path += "/" + url.PathEscape(names[0])
	}
	method := http.MethodGet
	var body any
	switch cmd {
	case "pause", "resume":
		method, body = http.MethodPost, map[string]any{"action": cmd}
	case "snapshot":
		method, body = http.MethodPost, map[string]any{"action": cmd, "confirm": *confirm}
	case "checkpoint":
		path += "/checkpoint"
		switch {
		case *set != "":
			method, body = http.MethodPut, map[string]any{"position": json.RawMessage(*set), "confirm": *confirm}
		case *reset:
			method = http.MethodDelete
			if *confirm {
				path += "?confirm=1"
			}
		}
	case "test":
		method, path = http.MethodPost, path+"/test"
	case "dry-run":
		method, path = http.MethodPost, path+"/dry-run"
		b := map[string]any{"limit": *limit}
		if *wait > 0 {
			b["timeout"] = wait.String()
		}
		if *fromStart {
			b["from"] = "start"
		}
		body = b
	case "dead-letters":
		path += "/dead-letters"
		q := url.Values{}
		switch {
		case *replay:
			method, path = http.MethodPost, path+"/replay"
			body = map[string]any{"ids": ids, "all": *all}
		case *drop:
			method = http.MethodDelete
			if *all {
				q.Set("all", "1")
			}
			for _, id := range ids {
				q.Add("id", strconv.FormatUint(id, 10))
			}
		default:
			if *after > 0 {
				q.Set("after", strconv.FormatUint(*after, 10))
			}
			if *limit > 0 {
				q.Set("limit", strconv.Itoa(*limit))
			}
		}
		if len(q) > 0 {
			path += "?" + q.Encode()
		}
	}
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body) // strings, numbers and JSON already checked
	}
	out, status, err := api.Do(method, path, data, "")
	if err == nil && status != http.StatusOK {
		err = api.Refused(status, out)
		if status == http.StatusConflict {
			err = fmt.Errorf("%w; give -confirm to go ahead", err)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "fit sync %s: %v\n", cmd, err)
		return 1
	}
	if *f.JSON {
		_, _ = stdout.Write(out)
		return 0
	}
	return printSync(cmd, out, stdout, stderr)
}

// printSync prints the Admin API's answer to cmd.
func printSync(cmd string, out []byte, stdout, stderr io.Writer) int {
	switch cmd {
	case "status":
		var all struct {
			Pipelines []json.RawMessage `json:"pipelines"`
		}
		if err := json.Unmarshal(out, &all); err == nil && all.Pipelines != nil {
			printSyncTable(stdout, all.Pipelines)
			return 0
		}
		printSyncStatus(stdout, out)
	case "pause", "resume", "snapshot":
		printSyncStatus(stdout, out)
	case "checkpoint":
		var c struct {
			Checkpoint *Checkpoint `json:"checkpoint"`
			// A reset answers with the pipeline's state.
			State string `json:"state"`
		}
		_ = json.Unmarshal(out, &c)
		switch {
		case c.Checkpoint != nil:
			fmt.Fprintf(stdout, "position %s\nsaved    %s\n", c.Checkpoint.Position, c.Checkpoint.Saved.Format(time.RFC3339))
			if j := c.Checkpoint.Job; j != nil {
				fmt.Fprintf(stdout, "job      %d read, %d written, %d failed\n", j.Read, j.Written, j.Failed)
			}
		case c.State != "":
			fmt.Fprintf(stdout, "the checkpoint is removed; the pipeline is %s\n", c.State)
		default:
			fmt.Fprintln(stdout, "no checkpoint yet")
		}
	case "test":
		var t struct {
			OK      bool         `json:"ok"`
			Results []TestResult `json:"results"`
		}
		_ = json.Unmarshal(out, &t)
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "PART\tMODULE\tRESULT")
		for _, r := range t.Results {
			res := "ok"
			switch {
			case !r.Tested:
				res = "not tested: " + r.Err
			case !r.OK:
				res = "failed: " + r.Err
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\n", r.Part, r.Module, res)
			for _, w := range r.Warnings {
				fmt.Fprintf(tw, "\t\twarning: %s\n", w)
			}
		}
		_ = tw.Flush()
		if !t.OK {
			fmt.Fprintln(stderr, "fit sync test: a connection test failed")
			return 1
		}
	case "dead-letters":
		return printDeadLetters(out, stdout, stderr)
	case "dry-run":
		var d DryRun
		_ = json.Unmarshal(out, &d)
		for _, r := range d.Records {
			fmt.Fprintf(stdout, "in   %s\n", r.In)
			if r.Err != "" {
				fmt.Fprintf(stdout, "  error %s\n", r.Err)
			}
			for _, o := range r.Out {
				fmt.Fprintf(stdout, "  out %s\n", o)
			}
		}
		end := fmt.Sprintf("%d records read", len(d.Records))
		switch {
		case d.Ended:
			end += ", to the source's end"
		case d.TimedOut:
			end += ", all there were before the wait ended"
		}
		fmt.Fprintln(stdout, end)
		if d.SourceErr != "" {
			fmt.Fprintf(stderr, "fit sync dry-run: the source failed: %s\n", d.SourceErr)
			return 1
		}
	}
	return 0
}

// syncStatus is what printing a pipeline's state reads of it.
type syncStatus struct {
	Status
	Checkpoint json.RawMessage `json:"checkpoint"`
}

func printSyncTable(w io.Writer, pipelines []json.RawMessage) {
	if len(pipelines) == 0 {
		fmt.Fprintln(w, "no pipeline runs")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "PIPELINE\tSTATE\tREAD\tACKED\tFAILED\tRATE/S\tLAG\tQUEUE\tERRORS")
	for _, raw := range pipelines {
		var s syncStatus
		_ = json.Unmarshal(raw, &s)
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%.1f\t%s\t%d\t%d\n", s.Name, s.State, s.Read, s.Acknowledged, s.Failed, s.Throughput,
			lagText(s.LagSeconds), s.Queue.Records, s.Errors)
	}
	_ = tw.Flush()
}

func lagText(sec float64) string {
	if sec == 0 {
		return "-"
	}
	return (time.Duration(sec * float64(time.Second))).Round(time.Millisecond).String()
}

func printSyncStatus(w io.Writer, raw []byte) {
	var s syncStatus
	_ = json.Unmarshal(raw, &s)
	fmt.Fprintf(w, "pipeline   %s\nstate      %s\n", s.Name, s.State)
	if len(s.Checkpoint) > 0 {
		fmt.Fprintf(w, "checkpoint %s\n", s.Checkpoint)
	}
	fmt.Fprintf(w, "records    %d read, %d acknowledged, %d failed, %.1f/s\n", s.Read, s.Acknowledged, s.Failed, s.Throughput)
	fmt.Fprintf(w, "queue      %d of %d records, %d of %d bytes\n", s.Queue.Records, s.Queue.MaxRecords, s.Queue.Bytes, s.Queue.MaxBytes)
	if s.LagSeconds > 0 {
		fmt.Fprintf(w, "lag        %s, last commit %s\n", lagText(s.LagSeconds), s.LastCommit.Format(time.RFC3339))
	}
	if l := s.SourceLag; l != nil {
		fmt.Fprintf(w, "behind     %d %s, as of %s\n", l.Behind, l.Unit, l.At.Format(time.RFC3339))
	}
	for _, k := range s.Sinks {
		fmt.Fprintf(w, "sink %-5s %d records, %d bytes in %d batches; %d errors, %d retries, %d failed\n", k.Name, k.Records, k.Bytes, k.Batches, k.Errors, k.Retries, k.Failed)
	}
	if d := s.DeadLetters; d != nil {
		fmt.Fprintf(w, "dead       %d written, %d not written, %d replayed", d.Written, d.NotWritten, d.Replayed)
		if st := d.Store; st != nil {
			fmt.Fprintf(w, "; %d kept of %d", st.Kept, st.MaxRecords)
		}
		fmt.Fprintln(w)
	}
	if j := s.Job; j != nil {
		fmt.Fprintf(w, "job        %d read, %d written, %d failed", j.Read, j.Written, j.Failed)
		if len(j.Chunks) > 0 {
			fmt.Fprintf(w, ", %d of %d chunks", j.ChunksDone, len(j.Chunks))
		}
		if j.ETA != "" {
			fmt.Fprintf(w, ", ETA %s", j.ETA)
		}
		fmt.Fprintln(w)
	}
	if !s.Next.IsZero() {
		fmt.Fprintf(w, "next       %s\n", s.Next.Format(time.RFC3339))
	}
	if s.Errors > 0 || s.Err != "" {
		fmt.Fprintf(w, "errors     %d, the last: %s\n", s.Errors, strings.TrimSpace(s.Err))
	}
}

// printDeadLetters prints a list of dead letters, a replay's result or a
// drop's.
func printDeadLetters(out []byte, stdout, stderr io.Writer) int {
	var a struct {
		Letters  []DeadLetter     `json:"letters"`
		Store    *DeadLetterStore `json:"store"`
		More     bool             `json:"more"`
		Replayed []uint64         `json:"replayed"`
		Failed   []ReplayFailure  `json:"failed"`
		Dropped  *int             `json:"dropped"`
	}
	_ = json.Unmarshal(out, &a)
	switch {
	case a.Dropped != nil:
		fmt.Fprintf(stdout, "%d dead letters dropped\n", *a.Dropped)
	case a.Store != nil:
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tSAVED\tAT\tATTEMPTS\tERROR")
		for _, l := range a.Letters {
			fmt.Fprintf(tw, "%d\t%s\t%s\t%d\t%s\n", l.ID, l.Saved.Format(time.RFC3339), l.At, l.Attempts, strings.TrimSpace(l.Error))
			fmt.Fprintf(tw, "\t%s\n", l.Record)
		}
		_ = tw.Flush()
		s := a.Store
		more := ""
		if a.More {
			more = "; more after the last, with -after"
		}
		fmt.Fprintf(stdout, "%d dead letters kept (%d of %d bytes, at most %d) in %s%s\n", s.Kept, s.Bytes, s.MaxBytes, s.MaxRecords, s.Path, more)
	default:
		fmt.Fprintf(stdout, "%d dead letters replayed and dropped\n", len(a.Replayed))
		for _, f := range a.Failed {
			fmt.Fprintf(stderr, "dead letter %d kept: %s\n", f.ID, f.Err)
		}
		if len(a.Failed) > 0 {
			return 1
		}
	}
	return 0
}
