package assistant

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/lesismal/fit/config"
)

// ToolProposalApply is the write tool: the conversation's pending proposal,
// applied through the path the panel's Apply takes, with the same checks and
// the same cache purges and media, BitTorrent and WebDAV steps.
const ToolProposalApply = "proposal_apply"

// proposalApplyArgs are what the write keeps of the proposal it applies: its
// id and revision, and the config's ETag and the media tag it was checked on.
type proposalApplyArgs struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	ETag     string `json:"etag"`
	MediaTag string `json:"media_tag,omitempty"`
}

// proposalApplyTool returns the proposal_apply tool.
func proposalApplyTool() *Tool {
	return &Tool{Name: ToolProposalApply, Group: GroupChange, Level: config.AssistantWrite, Kind: KindWrite,
		Description: "Apply this conversation's pending proposal, as the panel's Apply does: its config change as one new version with If-Match, then its cache purges and its media, BitTorrent and WebDAV steps, checked as the proposal was when it was shown. It waits for the person to confirm it in the panel (or is applied at once when their confirmations are off), and applies the proposal as it was checked: if the config changed it is offered again, and a proposal that does not check is not applied. Report the new version, the purges' and media steps' results, or why it was not applied. Call it when the person asks you to apply the proposal.",
		Parameters:  json.RawMessage(`{"type":"object","properties":{}}`),
		Prepare:     prepareProposalApply,
		Execute:     executeProposalApply,
	}
}

// prepareProposalApply checks the conversation's pending proposal and makes the
// write that would apply it, changing nothing: its view, checked on the running
// config, gives the card its members and diff, and the write keeps its revision,
// ETag and media tag. A proposal that does not check is not offered, and a stale
// one is offered again as the panel's apply would, then refused so the model
// reads it again.
func prepareProposalApply(c *Call) (*Write, error) {
	p, _, msg := c.a.pendingProposalOf(c.User, c.Conversation)
	if p == nil {
		return nil, errors.New(msg)
	}
	v, b, err := c.a.viewProposal(c.Context, c.User, c.Conversation, p, c.User)
	if err != nil {
		return nil, err
	}
	if v.Stale {
		offered := c.a.rebaseProposal(c.User, c.Conversation, p, b, c.User)
		return nil, fmt.Errorf("the config changed since the proposal was checked: nothing was applied; it is offered again on version %d, so read it and apply it again", offered.Version)
	}
	if !v.Valid {
		if len(v.Errors) > 0 {
			return nil, fmt.Errorf("the proposal does not check, so it cannot be applied: %s", validationProblems(v.Errors))
		}
		return nil, errors.New("the proposal does not check, so it cannot be applied: mend it with another propose step first")
	}
	args := proposalApplyArgs{ID: p.ID, Revision: p.Revision, ETag: v.ETag, MediaTag: v.MediaTag}
	raw, _ := json.Marshal(args)
	return &Write{Tool: ToolProposalApply, Summary: proposalWriteSummary(p), Args: raw, Members: v.Changed, Diff: v.Diff,
		Valid: v.Valid, Problems: v.Errors, BaseVersion: v.Version, BaseETag: v.ETag, Status: WritePending}, nil
}

// executeProposalApply applies the proposal w was prepared for, through
// applyProposal, the panel's own path, and answers what the model is told: the
// version, the purges and media steps, or the same reason the panel would give.
func executeProposalApply(c *Call, w *Write) (*Written, error) {
	var args proposalApplyArgs
	if err := json.Unmarshal(w.Args, &args); err != nil {
		return nil, fmt.Errorf("the write's arguments do not load: %v", err)
	}
	status, res, _ := c.a.applyProposal(c.User, c.User, c.Conversation, proposalBody{ID: args.ID, Revision: args.Revision,
		ETag: args.ETag, MediaTag: args.MediaTag}, c.inChat)
	if status == 200 {
		out := map[string]any{"outcome": res.Outcome}
		if res.Version > 0 {
			out["version"], out["etag"] = res.Version, res.ETag
		}
		if len(res.Warnings) > 0 {
			out["warnings"] = res.Warnings
		}
		if len(res.Purged) > 0 {
			out["purged"] = res.Purged
		}
		if len(res.Media) > 0 {
			out["media"] = res.Media
		}
		return &Written{Version: res.Version, Text: jsonText(out)}, nil
	}
	if status == 412 {
		// The config changed, or what uses the files it changes did: the proposal is offered again, and the
		// write expires, as a stale write does.
		return nil, errWriteStale(res.Error)
	}
	if res.Error == "" {
		res.Error = fmt.Sprintf("the proposal was not applied (status %d)", status)
	}
	return nil, errors.New(res.Error)
}

// proposalWriteSummary says in a few words what the write applies, for the
// confirm card.
func proposalWriteSummary(p *Proposal) string {
	var parts []string
	for i, st := range p.Steps {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("and %d more", len(p.Steps)-3))
			break
		}
		parts = append(parts, clip(st.Summary, 120))
	}
	return fmt.Sprintf("Apply the conversation's proposal (%d steps): %s", len(p.Steps), strings.Join(parts, "; "))
}

// pendingProposalOf returns a copy of the proposal user's conversation id
// holds, and the status and message when there is none: no conversation, or
// no pending proposal. It is called in the chat that holds the conversation,
// whose proposal the chat itself may be adding to, so being busy is not a
// refusal.
func (a *Assistant) pendingProposalOf(user, id string) (*Proposal, int, string) {
	a.chats.mu.Lock()
	conv := a.userLocked(user).conversation(id)
	var p *Proposal
	if conv != nil {
		p = conv.Proposal.clone()
	}
	a.chats.mu.Unlock()
	switch {
	case conv == nil:
		return nil, 404, "no conversation " + id
	case p == nil:
		return nil, 404, "the conversation has no pending proposal to apply: propose a change first"
	}
	return p, 0, ""
}
