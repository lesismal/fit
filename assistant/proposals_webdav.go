package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/lesismal/fit/config"
)

// The WebDAV propose tool (M3). As the media and BitTorrent propose tools,
// it adds a step to the conversation's one pending proposal and changes
// nothing: removing a lock is an action on the webdav handler's shares,
// not config, which goes with a config change of any kind and runs after
// it, in the order proposed, through DELETE /webdav/locks/{token} as the
// person who applies the proposal after its second confirm. It shares the
// media steps' place in the proposal (MediaAction), so that the panel, the
// apply and the audit treat them alike.
const (
	ToolWebDAVUnlockPropose = "webdav_unlock_propose"
	// WebDAVUnlock is the operation of a proposal's lock steps.
	WebDAVUnlock = "webdav_unlock"
)

// The bounds of the WebDAV steps.
const (
	// maxWebDAVUnlocks bounds the locks one step removes.
	maxWebDAVUnlocks = 100
)

// LockRef is a lock a step removes: its id, as webdav_locks lists it, and,
// for the person's view, the path it locks and the share it is on.
type LockRef struct {
	ID        string `json:"id"`
	Root      string `json:"root,omitempty"`
	Path      string `json:"path,omitempty"`
	Principal string `json:"principal,omitempty"`
}

// webdavProposeTools returns the WebDAV propose tool.
func webdavProposeTools() []*Tool {
	note := " The step joins the conversation's one pending proposal, with any config change, and runs after it when the person applies the proposal, in the panel, after a second confirm. You cannot apply it."
	return []*Tool{
		{Name: ToolWebDAVUnlockPropose, Group: GroupWebDAV, Level: config.AssistantPropose,
			Description: "Propose removing locks the webdav handler holds, each by its id as webdav_locks lists it (at most 100), for a client that crashed and left one behind. The file becomes writable by other clients at once, and the client that took the lock is refused when it writes with its token. Name only a lock you have read and whose client is gone; say whose lock it was." + note,
			Parameters:  json.RawMessage(`{"type":"object","properties":{` + summarySchema + `,"locks":{"type":"array","items":{"type":"string","description":"a lock's id, as webdav_locks lists it"},"minItems":1,"maxItems":100}},"required":["summary","locks"]}`),
			Run:         toolPropose(ToolWebDAVUnlockPropose)},
	}
}

// isWebDAVTool reports whether name is the WebDAV propose tool.
func isWebDAVTool(name string) bool { return name == ToolWebDAVUnlockPropose }

// webdavStep checks the WebDAV step i and adds what it does to b.
func (b *built) webdavStep(a *Assistant, ctx context.Context, i int, args stepArgs) error {
	switch {
	case len(args.Locks) == 0 || len(args.Locks) > maxWebDAVUnlocks:
		return fmt.Errorf("locks are 1 to %d locks, each by its id as webdav_locks lists it", maxWebDAVUnlocks)
	}
	ids := make([]string, 0, len(args.Locks))
	for _, id := range args.Locks {
		s, err := checkLockID(id)
		if err != nil {
			return err
		}
		if slices.Contains(ids, s) {
			return fmt.Errorf("the lock %s is named twice", s)
		}
		if slices.ContainsFunc(b.media, func(m MediaAction) bool {
			return m.Op == WebDAVUnlock && slices.ContainsFunc(m.Locks, func(l LockRef) bool { return l.ID == s })
		}) {
			return fmt.Errorf("the proposal removes the lock %s already", s)
		}
		ids = append(ids, s)
	}
	var root string
	all, err := a.webdavLocksNow(ctx, "")
	if err != nil {
		return err
	}
	m := MediaAction{Step: i + 1, Tool: ToolWebDAVUnlockPropose, Op: WebDAVUnlock}
	var gone []string
	for _, id := range ids {
		k := slices.IndexFunc(all, func(l webdavLockAnswer) bool { return l.Token == id })
		if k < 0 {
			gone = append(gone, id)
			continue
		}
		l := all[k]
		if root == "" {
			root = l.Root
		}
		m.Locks = append(m.Locks, LockRef{ID: l.Token, Root: l.Root, Path: l.Path, Principal: l.Principal})
	}
	if len(m.Locks) == 0 {
		return errors.New("none of the locks named is held now: read them again with webdav_locks")
	}
	m.Root = root
	if len(gone) > 0 {
		m.Warning = fmt.Sprintf("%d of the locks are not held any more, and are left out: %s", len(gone), strings.Join(gone, ", "))
	}
	b.media = append(b.media, m)
	return nil
}

// applyWebDAV removes the locks of a step as user, the person who applies
// the proposal: the Admin API's DELETE /webdav/locks/{token}. A lock
// already gone is counted, not an error.
func (a *Assistant) applyWebDAV(ctx context.Context, user string, m MediaAction) mediaResult {
	res := mediaResult{Step: m.Step, Tool: m.Tool, Op: m.Op}
	removed, gone := 0, 0
	var err error
	for _, l := range m.Locks {
		ans, e := a.apiAs(ctx, user, "DELETE", "/webdav/locks/"+url.PathEscape(l.ID), "", "", nil)
		if e != nil {
			if err == nil {
				err = e
			}
			continue
		}
		switch {
		case ans.status/100 == 2:
			removed++
		case ans.status == 404:
			gone++
		case err == nil:
			err = ans.err()
		}
	}
	if err != nil {
		res.Error = err.Error()
		var ae *apiError
		if errors.As(err, &ae) {
			res.Error = ae.Msg
		}
	}
	res.Result, _ = json.Marshal(map[string]int{"unlocked": removed, "unlocked_already": gone})
	return res
}
