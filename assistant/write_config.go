package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/lesismal/fit/config"
)

// ToolConfigWrite is the write tool: a change like config_propose's, checked
// as fit validate and the Admin API's dry run check it and saved as one new
// version, at once when the user's confirm_writes is off or after the person
// confirms it in the panel.
const ToolConfigWrite = "config_write"

// configWriteArgs are config_write's arguments: config_propose's change,
// without the notes of a moved config and without another step kind.
type configWriteArgs struct {
	Summary string          `json:"summary"`
	Members json.RawMessage `json:"members"`
	Ops     []patchOp       `json:"ops"`
}

// writeTools returns the write tools.
func writeTools() []*Tool {
	return []*Tool{configWriteTool(), proposalApplyTool(), adminExecTool()}
}

// configWriteTool returns the config_write tool.
func configWriteTool() *Tool {
	return &Tool{
		Name: ToolConfigWrite, Group: GroupChange, Level: config.AssistantWrite, Kind: KindWrite,
		Description: "Save a change to fit's config: top-level members set whole (members), or operations at JSON pointers (ops: add, replace or remove; /routes/- appends). fit checks the change as fit validate does and with a dry run through the Admin API, and only a change that checks is saved, as one new version: after the person confirms it in the panel, or at once when their confirmations are off. Read the config first, change only what was asked, copy [redacted] values back where they were, never write a secret, and report the new version and its warnings. If the config changed since you read it, read it again and save the change again.",
		Parameters:  json.RawMessage(`{"type":"object","properties":{` + summarySchema + `,"members":{"type":"object","description":"top-level members set to these values; null removes one"},"ops":{"type":"array","items":{"type":"object","properties":{"op":{"type":"string","enum":["add","replace","remove"]},"path":{"type":"string","description":"a JSON pointer, as /routes/0/handle or /upstreams/-"},"value":{"description":"the value of an add or a replace"}},"required":["op","path"]}}},"required":["summary"]}`),
		Prepare:     prepareConfigWrite,
		Execute:     executeConfigWrite,
	}
}

// prepareConfigWrite checks a config_write call and makes the write it would
// make, saving nothing: the change must check as fit validate and through the
// Admin API's dry run, and its errors name each path.
func prepareConfigWrite(c *Call) (*Write, error) {
	var args configWriteArgs
	if err := c.Decode(&args); err != nil {
		return nil, err
	}
	b, err := configWriteChange(c, args)
	if err != nil {
		return nil, err
	}
	if err := c.a.dryRunConfig(c.Context, b); err != nil {
		return nil, configWriteRefused(err)
	}
	raw, _ := json.Marshal(args)
	return &Write{Tool: ToolConfigWrite, Summary: args.Summary, Args: raw, Members: b.changed, Diff: c.a.configWriteDiff(c.Context, b),
		Valid: true, BaseVersion: b.cur.version, BaseETag: b.cur.etag, Status: WritePending}, nil
}

// executeConfigWrite saves the change w prepared, on the config it was checked
// on: through the one save a config change takes, with If-Match w's ETag.
func executeConfigWrite(c *Call, w *Write) (*Written, error) {
	var args configWriteArgs
	if err := json.Unmarshal(w.Args, &args); err != nil {
		return nil, fmt.Errorf("the write's arguments do not load: %v", err)
	}
	b, err := configWriteChange(c, args)
	if err != nil {
		return nil, err
	}
	if w.BaseETag != "" && b.cur.etag != w.BaseETag {
		return nil, errWriteStale(fmt.Sprintf("the config changed since this write was checked (version %d is now %d): nothing was saved; read it again and save the change again", w.BaseVersion, b.cur.version))
	}
	ans, err := c.a.applyConfig(c.Context, b)
	if err != nil {
		return nil, configWriteRefused(err)
	}
	out := map[string]any{"version": ans.Version, "warnings": ans.Warnings}
	if d, err := c.a.diff(c.Context, b, "json"); err == nil && d != "" {
		out["diff"] = d
	}
	return &Written{Version: ans.Version, Text: jsonText(out)}, nil
}

// configWriteChange checks a config_write's change on the running config as
// config_propose's step: the arguments must make one patch that checks, and
// nothing is saved here.
func configWriteChange(c *Call, args configWriteArgs) (*built, error) {
	step, err := configWriteStep(args)
	if err != nil {
		return nil, err
	}
	b, err := c.a.build(c.Context, c.a.redactor(c.Settings), []ProposalStep{step})
	if err != nil {
		return nil, err
	}
	if len(b.stepErrs) > 0 && b.stepErrs[0] != "" {
		return nil, errors.New(b.stepErrs[0])
	}
	if !b.valid {
		if b.kind == KindPatch && len(b.changed) == 0 {
			return nil, errors.New("the change changes nothing, so nothing is saved: say what it sets, adds or removes")
		}
		if len(b.errors) > 0 {
			return nil, fmt.Errorf("the change does not check, so nothing is saved: %s", validationProblems(b.errors))
		}
		return nil, errors.New("the change does not check, so nothing is saved: change what was asked, and only that")
	}
	if b.kind != KindPatch || len(b.changed) == 0 {
		return nil, errors.New("the change changes nothing, so nothing is saved: say what it sets, adds or removes")
	}
	return b, nil
}

// configWriteStep returns config_write's arguments as the config_propose step
// the build checks and the save applies: its own, without the notes of a moved
// config.
func configWriteStep(args configWriteArgs) (ProposalStep, error) {
	m := map[string]any{"summary": args.Summary}
	if len(bytes.TrimSpace(args.Members)) > 0 && !bytes.Equal(bytes.TrimSpace(args.Members), []byte("null")) {
		m["members"] = json.RawMessage(args.Members)
	}
	if len(args.Ops) > 0 {
		m["ops"] = args.Ops
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return ProposalStep{}, err
	}
	return ProposalStep{Tool: ToolConfigPropose, Summary: args.Summary, Args: raw}, nil
}

// configWriteRefused turns the Admin API's refusal of a change into what the
// model is told: a change that does not check with each path's error, a config
// that moved on as a stale write, and the answer itself otherwise.
func configWriteRefused(err error) error {
	var ae *apiError
	if !errors.As(err, &ae) {
		return err
	}
	switch {
	case ae.Status == 412:
		return errWriteStale("the config changed since it was read: nothing was saved; read it again, then save the change again")
	case len(ae.Errors) > 0:
		return fmt.Errorf("the change does not check, so nothing is saved: %s", apiProblems(ae.Errors))
	}
	return err
}

// configWriteDiff returns the change in each of the diff's formats, a diff
// that cannot be rendered saying why in its place.
func (a *Assistant) configWriteDiff(ctx context.Context, b *built) map[string]string {
	out := make(map[string]string, len(diffFormats))
	for _, f := range diffFormats {
		d, err := a.diff(ctx, b, f)
		if err != nil {
			d = "(the diff could not be rendered in " + f + ": " + err.Error() + ")"
		}
		out[f] = d
	}
	return out
}

// validationProblems returns the config's validation errors as one message,
// each at its path.
func validationProblems(errs []validationError) string {
	parts := make([]string, 0, len(errs))
	for i, e := range errs {
		if i == 20 {
			parts = append(parts, fmt.Sprintf("and %d more", len(errs)-20))
			break
		}
		parts = append(parts, problemAt(e.Path, e.Msg))
	}
	return strings.Join(parts, "; ")
}

// apiProblems returns the Admin API's config errors as one message, each at
// its path.
func apiProblems(errs []apiProblem) string {
	parts := make([]string, 0, len(errs))
	for i, e := range errs {
		if i == 20 {
			parts = append(parts, fmt.Sprintf("and %d more", len(errs)-20))
			break
		}
		parts = append(parts, problemAt(e.Path, e.Message))
	}
	return strings.Join(parts, "; ")
}

func problemAt(path, msg string) string {
	if path == "" {
		return msg
	}
	return path + ": " + msg
}
