package fitsync

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/module/adminapi"
)

// The Admin API's endpoints for the sync role's pipelines (I188), which fit
// sync calls, added to the API with module.RegisterAdmin under
// AdminCapability:
//
//	GET    /sync/pipelines                    every pipeline's state: {"pipelines": [...]}
//	GET    /sync/pipelines/{name}             one pipeline's: its state, checkpoint,
//	                                          queue, counts, throughput, lag and errors
//	POST   /sync/pipelines/{name}             an action: {"action": "pause"},
//	                                          {"action": "resume"}, or {"action":
//	                                          "snapshot", "confirm": true}, the
//	                                          source read again from its start
//	GET    /sync/pipelines/{name}/checkpoint  the checkpoint file: {"checkpoint": ...}
//	PUT    /sync/pipelines/{name}/checkpoint  set it: {"position", "confirm"}
//	DELETE /sync/pipelines/{name}/checkpoint  reset it: ?confirm=1
//	POST   /sync/pipelines/{name}/test        test its connectors' connections
//	POST   /sync/pipelines/{name}/dry-run     read its first records through its
//	                                          transforms: {"limit", "timeout",
//	                                          "from": "checkpoint" | "start"}
//	POST   /sync/test                         the same for a pipeline's config not
//	POST   /sync/dry-run                      applied: {"pipeline": {...}, ...}
//	GET    /sync/pipelines/{name}/dead-letters
//	                                          the dead letters a dead_letters sink
//	                                          keeps, oldest first: ?after=ID&limit=N
//	POST   /sync/pipelines/{name}/dead-letters/replay
//	                                          write them to the sinks again:
//	                                          {"ids": [...]} or {"all": true}
//	DELETE /sync/pipelines/{name}/dead-letters
//	                                          drop them: ?id=ID&id=... or ?all=1
//
// A change of the checkpoint that would skip or replay records (setting
// another position, a reset or a snapshot while there is a checkpoint) is
// answered 409 unless it says confirm. An action is not kept in the
// config: a pipeline paused stays paused across reloads that keep it, and
// runs again when fit starts again. A dry run writes nothing and saves no
// position.

// AdminCapability is the capability GET /node lists the endpoints under.
const AdminCapability = "sync"

func init() {
	module.RegisterAdmin(module.AdminExtension{
		Capability: AdminCapability,
		Endpoints: []module.AdminEndpoint{
			adminEndpoint("GET /sync/pipelines", adminAPI.syncPipelines),
			adminEndpoint("GET /sync/pipelines/{name}", adminAPI.syncPipeline),
			adminEndpoint("POST /sync/pipelines/{name}", adminAPI.syncAction),
			adminEndpoint("GET /sync/pipelines/{name}/checkpoint", adminAPI.syncCheckpoint),
			adminEndpoint("PUT /sync/pipelines/{name}/checkpoint", adminAPI.syncSetCheckpoint),
			adminEndpoint("DELETE /sync/pipelines/{name}/checkpoint", adminAPI.syncResetCheckpoint),
			adminEndpoint("POST /sync/pipelines/{name}/test", adminAPI.syncTestRunning),
			adminEndpoint("POST /sync/pipelines/{name}/dry-run", adminAPI.syncDryRunRunning),
			adminEndpoint("POST /sync/test", adminAPI.syncTestConfig),
			adminEndpoint("POST /sync/dry-run", adminAPI.syncDryRunConfig),
			adminEndpoint("GET /sync/pipelines/{name}/dead-letters", adminAPI.syncDeadLetters),
			adminEndpoint("POST /sync/pipelines/{name}/dead-letters/replay", adminAPI.syncReplay),
			adminEndpoint("DELETE /sync/pipelines/{name}/dead-letters", adminAPI.syncDropDeadLetters),
		},
	})
}

// adminAPI serves the endpoints on an Admin API, its host.
type adminAPI struct{ host module.AdminHost }

// adminEndpoint is the endpoint pattern that h serves.
func adminEndpoint(pattern string, h func(adminAPI, http.ResponseWriter, *http.Request)) module.AdminEndpoint {
	return module.AdminEndpoint{Pattern: pattern, Serve: func(host module.AdminHost) http.Handler {
		a := adminAPI{host}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h(a, w, r) })
	}}
}

// syncRuntime is the sync role's runtime, or nil once it has answered 404.
func (api adminAPI) syncRuntime(w http.ResponseWriter) *Runtime {
	rt := Lookup(api.host.Engine())
	if rt == nil {
		adminapi.WriteError(w, http.StatusNotFound, "the sync role does not run here")
	}
	return rt
}

// syncError answers err, a sync control's: a pipeline not running, a
// change not confirmed, or else the checkpoint file that could not be read
// or written.
func syncError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrNoPipeline), errors.Is(err, ErrNoDeadLetters):
		status = http.StatusNotFound
	case errors.Is(err, ErrConfirm):
		status = http.StatusConflict
	}
	adminapi.WriteError(w, status, err.Error())
}

// syncPipelines answers GET /sync/pipelines.
func (api adminAPI) syncPipelines(w http.ResponseWriter, _ *http.Request) {
	if rt := api.syncRuntime(w); rt != nil {
		adminapi.WriteJSON(w, http.StatusOK, map[string]any{"pipelines": rt.Status()})
	}
}

// syncPipeline answers GET /sync/pipelines/{name}.
func (api adminAPI) syncPipeline(w http.ResponseWriter, r *http.Request) {
	rt := api.syncRuntime(w)
	if rt == nil {
		return
	}
	st, err := rt.Pipeline(r.PathValue("name"))
	if err != nil {
		syncError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, st)
}

// syncActionBody is the body of POST /sync/pipelines/{name}.
type syncActionBody struct {
	Action  string `json:"action"`
	Confirm bool   `json:"confirm"`
}

// syncAction answers POST /sync/pipelines/{name}.
func (api adminAPI) syncAction(w http.ResponseWriter, r *http.Request) {
	rt := api.syncRuntime(w)
	if rt == nil {
		return
	}
	var a syncActionBody
	if !adminapi.ReadJSON(w, r, api.host.MaxBody(), &a) {
		return
	}
	name := r.PathValue("name")
	var st Status
	var err error
	switch a.Action {
	case "pause":
		st, err = rt.Pause(name)
	case "resume":
		st, err = rt.Resume(name)
	case "snapshot":
		st, err = rt.Snapshot(name, a.Confirm)
	default:
		adminapi.WriteError(w, http.StatusBadRequest, "the action is pause, resume or snapshot, not "+strconv.Quote(a.Action))
		return
	}
	if err != nil {
		syncError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, st)
}

// checkpointBody is a checkpoint's answer: the file, null when none was
// saved yet.
type checkpointBody struct {
	Checkpoint *Checkpoint `json:"checkpoint"`
}

// syncCheckpoint answers GET /sync/pipelines/{name}/checkpoint.
func (api adminAPI) syncCheckpoint(w http.ResponseWriter, r *http.Request) {
	rt := api.syncRuntime(w)
	if rt == nil {
		return
	}
	c, err := rt.Checkpoint(r.PathValue("name"))
	if err != nil {
		syncError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, checkpointBody{c})
}

// setCheckpointBody is the body of PUT /sync/pipelines/{name}/checkpoint.
type setCheckpointBody struct {
	Position json.RawMessage `json:"position"`
	Confirm  bool            `json:"confirm"`
}

// syncSetCheckpoint answers PUT /sync/pipelines/{name}/checkpoint.
func (api adminAPI) syncSetCheckpoint(w http.ResponseWriter, r *http.Request) {
	rt := api.syncRuntime(w)
	if rt == nil {
		return
	}
	var b setCheckpointBody
	data, ok := adminapi.ReadBody(w, r, api.host.MaxBody(), "application/json")
	if !ok {
		return
	}
	if err := json.Unmarshal(data, &b); err != nil {
		adminapi.WriteError(w, http.StatusBadRequest, "the body: "+err.Error())
		return
	}
	c, err := rt.SetCheckpoint(r.PathValue("name"), b.Position, b.Confirm)
	switch {
	case err == nil:
		adminapi.WriteJSON(w, http.StatusOK, checkpointBody{c})
	case errors.Is(err, ErrNoPipeline), errors.Is(err, ErrConfirm):
		syncError(w, err)
	default:
		// The position is what is wrong.
		adminapi.WriteError(w, http.StatusBadRequest, err.Error())
	}
}

// syncResetCheckpoint answers DELETE /sync/pipelines/{name}/checkpoint.
func (api adminAPI) syncResetCheckpoint(w http.ResponseWriter, r *http.Request) {
	rt := api.syncRuntime(w)
	if rt == nil {
		return
	}
	confirm, _ := strconv.ParseBool(r.URL.Query().Get("confirm"))
	st, err := rt.ResetCheckpoint(r.PathValue("name"), confirm)
	if err != nil {
		syncError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, st)
}

// syncTestRunning answers POST /sync/pipelines/{name}/test.
func (api adminAPI) syncTestRunning(w http.ResponseWriter, r *http.Request) {
	rt := api.syncRuntime(w)
	if rt == nil {
		return
	}
	res, err := rt.Test(r.Context(), r.PathValue("name"))
	if err != nil {
		syncError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, testBody(res))
}

// testBody is a connection test's answer: ok when every connector tested
// passed.
func testBody(res []TestResult) map[string]any {
	return map[string]any{"ok": Passed(res), "results": res}
}

// dryRunBody is the body of a dry run.
type dryRunBody struct {
	// Pipeline is the config of the pipeline, for POST /sync/dry-run and
	// POST /sync/test.
	Pipeline json.RawMessage `json:"pipeline,omitempty"`
	Limit    int             `json:"limit,omitempty"`
	// Timeout is a duration, as 5s.
	Timeout string `json:"timeout,omitempty"`
	// From is checkpoint, the default, or start.
	From string `json:"from,omitempty"`
}

func (b *dryRunBody) options(w http.ResponseWriter) (DryRunOptions, bool) {
	o := DryRunOptions{Limit: b.Limit}
	if b.Timeout != "" {
		d, err := time.ParseDuration(b.Timeout)
		if err != nil || d <= 0 || d > MaxDryRunTimeout {
			adminapi.WriteError(w, http.StatusBadRequest, "timeout is a duration up to "+MaxDryRunTimeout.String()+", as 5s, not "+strconv.Quote(b.Timeout))
			return o, false
		}
		o.Timeout = d
	}
	switch b.From {
	case "", "checkpoint":
	case "start":
		o.FromStart = true
	default:
		adminapi.WriteError(w, http.StatusBadRequest, "from is checkpoint or start, not "+strconv.Quote(b.From))
		return o, false
	}
	if b.Limit < 0 || b.Limit > MaxDryRunRecords {
		adminapi.WriteError(w, http.StatusBadRequest, "limit is from 1 to "+strconv.Itoa(MaxDryRunRecords))
		return o, false
	}
	return o, true
}

// syncDryRunRunning answers POST /sync/pipelines/{name}/dry-run.
func (api adminAPI) syncDryRunRunning(w http.ResponseWriter, r *http.Request) {
	rt := api.syncRuntime(w)
	if rt == nil {
		return
	}
	var b dryRunBody
	if !adminapi.ReadJSON(w, r, api.host.MaxBody(), &b) {
		return
	}
	o, ok := b.options(w)
	if !ok {
		return
	}
	d, err := rt.DryRun(r.Context(), r.PathValue("name"), o)
	if err != nil {
		syncError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, d)
}

// postedPipeline decodes the pipeline a body names, or answers 400.
func postedPipeline(w http.ResponseWriter, b *dryRunBody) *config.SyncPipeline {
	if len(b.Pipeline) == 0 {
		adminapi.WriteError(w, http.StatusBadRequest, "name the pipeline's config: {\"pipeline\": {...}}")
		return nil
	}
	p, err := ParsePipeline(b.Pipeline)
	if err != nil {
		adminapi.WriteError(w, http.StatusBadRequest, err.Error())
		return nil
	}
	return p
}

// syncTestConfig answers POST /sync/test: the connections of a pipeline's
// config, which need not be applied, tested with its modules loaded anew.
func (api adminAPI) syncTestConfig(w http.ResponseWriter, r *http.Request) {
	var b dryRunBody
	if !adminapi.ReadJSON(w, r, api.host.MaxBody(), &b) {
		return
	}
	p := postedPipeline(w, &b)
	if p == nil {
		return
	}
	res, err := TestPipeline(r.Context(), p, api.host.Engine())
	if err != nil {
		adminapi.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, testBody(res))
}

// syncDryRunConfig answers POST /sync/dry-run: a dry run of a pipeline's
// config, which need not be applied, from its source's start.
func (api adminAPI) syncDryRunConfig(w http.ResponseWriter, r *http.Request) {
	var b dryRunBody
	if !adminapi.ReadJSON(w, r, api.host.MaxBody(), &b) {
		return
	}
	p := postedPipeline(w, &b)
	if p == nil {
		return
	}
	if b.From == "checkpoint" {
		adminapi.WriteError(w, http.StatusBadRequest, "a pipeline's config has no checkpoint: it is read from its start")
		return
	}
	b.From = "start"
	o, ok := b.options(w)
	if !ok {
		return
	}
	d, err := DryRunPipeline(r.Context(), p, nil, api.host.Engine(), o)
	if err != nil {
		adminapi.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, d)
}

// syncDeadLetters answers GET /sync/pipelines/{name}/dead-letters.
func (api adminAPI) syncDeadLetters(w http.ResponseWriter, r *http.Request) {
	rt := api.syncRuntime(w)
	if rt == nil {
		return
	}
	q := r.URL.Query()
	var after uint64
	if v := q.Get("after"); v != "" {
		var err error
		if after, err = strconv.ParseUint(v, 10, 64); err != nil {
			adminapi.WriteError(w, http.StatusBadRequest, "after is a dead letter's id, not "+strconv.Quote(v))
			return
		}
	}
	limit := 0
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxDeadLetterPage {
			adminapi.WriteError(w, http.StatusBadRequest, "limit is from 1 to "+strconv.Itoa(MaxDeadLetterPage))
			return
		}
		limit = n
	}
	page, err := rt.DeadLetters(r.PathValue("name"), after, limit)
	if err != nil {
		syncError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, page)
}

// replayBody is the body of POST /sync/pipelines/{name}/dead-letters/replay.
type replayBody struct {
	IDs []uint64 `json:"ids"`
	All bool     `json:"all"`
}

// syncReplay answers POST /sync/pipelines/{name}/dead-letters/replay.
func (api adminAPI) syncReplay(w http.ResponseWriter, r *http.Request) {
	rt := api.syncRuntime(w)
	if rt == nil {
		return
	}
	var b replayBody
	if !adminapi.ReadJSON(w, r, api.host.MaxBody(), &b) {
		return
	}
	switch {
	case b.All && len(b.IDs) > 0:
		adminapi.WriteError(w, http.StatusBadRequest, "give ids or all, not both")
		return
	case !b.All && len(b.IDs) == 0:
		adminapi.WriteError(w, http.StatusBadRequest, "name the dead letters to replay: {\"ids\": [...]}, or {\"all\": true}")
		return
	}
	res, err := rt.ReplayDeadLetters(r.Context(), r.PathValue("name"), b.IDs)
	if err != nil {
		// A replay that wrote some letters, and could not drop them all
		// from the file, is a 500: they stay, and are written again.
		syncError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, res)
}

// syncDropDeadLetters answers DELETE /sync/pipelines/{name}/dead-letters.
func (api adminAPI) syncDropDeadLetters(w http.ResponseWriter, r *http.Request) {
	rt := api.syncRuntime(w)
	if rt == nil {
		return
	}
	q := r.URL.Query()
	all, _ := strconv.ParseBool(q.Get("all"))
	var ids []uint64
	for _, v := range q["id"] {
		id, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			adminapi.WriteError(w, http.StatusBadRequest, "id is a dead letter's id, not "+strconv.Quote(v))
			return
		}
		ids = append(ids, id)
	}
	switch {
	case all && len(ids) > 0:
		adminapi.WriteError(w, http.StatusBadRequest, "give id or all, not both")
		return
	case !all && len(ids) == 0:
		adminapi.WriteError(w, http.StatusBadRequest, "name the dead letters to drop: ?id=ID, or ?all=1")
		return
	}
	n, err := rt.DropDeadLetters(r.PathValue("name"), ids)
	if err != nil {
		syncError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, map[string]int{"dropped": n})
}
