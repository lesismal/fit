package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/lesismal/fit/config"
)

// The WebDAV tools (M3). The read tools here and the propose tool of
// proposals_webdav.go read the shares of the `webdav` handler (I237–I242)
// through the Admin API in process, as the workbench's WebDAV page does:
// each directory served, its counters and its locks, and a lock removed by
// a proposal the person applies. The routes' settings, the users and the
// read-only lists, are the config's, read with config_get. A lock token is
// shown as the lock's id, which is what a removal names: a member named
// token reads as a secret, and this one is not one the model must not see.

// GroupWebDAV is the WebDAV tools' group.
const GroupWebDAV = "webdav"

// The bounds of the WebDAV tools' own work.
const (
	// defaultWebDAVLocks and maxWebDAVLocks bound webdav_locks' page.
	defaultWebDAVLocks = 100
	maxWebDAVLocks     = 500
	// maxWebDAVLock bounds a lock's id, a urn:uuid.
	maxWebDAVLock = 256
)

// webdavTools returns the WebDAV tools: the read tools here, and the
// propose tool of proposals_webdav.go.
func webdavTools() []*Tool {
	return append([]*Tool{
		{Name: "webdav_shares", Group: GroupWebDAV, Level: config.AssistantRead,
			Description: "The directories served over WebDAV now (the `webdav` handler): each one's root, how it keeps its locks (memory, or redis with shared_locks), the locks held against their bound, the handlers serving it, its requests by method, bytes uploaded and downloaded, the uploads that replaced their target and those that failed, and the requests refused for the disk (503). A route's settings, its users and its read-only lists, are in the config: config_get with members [\"routes\"] shows the routes whose handler is webdav.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"root":{"type":"string","description":"one share's root directory, as the route's webdav params name it; all when left out"}}}`),
			Run:         toolWebDAVShares},
		{Name: "webdav_locks", Group: GroupWebDAV, Level: config.AssistantRead,
			Description: "The locks WebDAV clients hold on the shares: each one's root, the path it locks, its id (the token a removal names), its depth and scope (exclusive or shared), the user (principal) whose lock it is, its owner and when it ends unless refreshed. Filters: the share's root, and a page. A lock a client that crashed left behind is removed by the person on the WebDAV page, or by a proposal of webdav_unlock_propose. Locks kept in Redis answer an error while Redis cannot be reached.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"root":{"type":"string","description":"one share's root directory, as webdav_shares lists it"},"offset":{"type":"integer"},"limit":{"type":"integer","description":"the most locks, 100 when left out, at most 500"}}}`),
			Run:         toolWebDAVLocks},
	}, webdavProposeTools()...)
}

// webdavShare is a share as GET /webdav answers it.
type webdavShare struct {
	Root            string            `json:"root"`
	LocksIn         string            `json:"locks_in"`
	Handlers        int               `json:"handlers"`
	Locks           int               `json:"locks"`
	MaxLocks        int               `json:"max_locks"`
	Requests        map[string]uint64 `json:"requests"`
	UploadedBytes   uint64            `json:"uploaded_bytes"`
	DownloadedBytes uint64            `json:"downloaded_bytes"`
	Puts            uint64            `json:"puts"`
	PutsFailed      uint64            `json:"puts_failed"`
	Overloaded      uint64            `json:"overloaded"`
	PoolQueued      int               `json:"pool_queued"`
}

// webdavLock is a lock as GET /webdav/locks answers it, its token as the
// lock's id.
type webdavLock struct {
	Root      string `json:"root"`
	Path      string `json:"path"`
	ID        string `json:"id"`
	Depth     string `json:"depth"`
	Scope     string `json:"scope"`
	Principal string `json:"principal,omitempty"`
	Owner     string `json:"owner,omitempty"`
	Expires   string `json:"expires,omitempty"`
}

// webdavJSON reads path from the Admin API into v, saying whether this
// fit serves the webdav handler at all: a build without it, or a fit with
// no route using it, answers 404.
func (a *Assistant) webdavJSON(ctx context.Context, path string, v any) error {
	body, err := a.apiJSON(ctx, "GET", path, "", nil)
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.Status == 404 {
			return errors.New("this fit serves no WebDAV share: the webdav handler is not in this build, or no route uses it")
		}
		return err
	}
	if len(body) == 0 || string(body) == "null" {
		body = []byte("[]")
	}
	return json.Unmarshal(body, v)
}

// webdavAPI reads path into v, on the call's context: a member's, when the
// call names one.
func (c *Call) webdavAPI(path string, v any) error {
	return c.a.webdavJSON(c.Context, path, v)
}

// toolWebDAVShares reads the shares served, by root.
func toolWebDAVShares(c *Call) (string, error) {
	var a struct {
		Root string `json:"root"`
	}
	if err := c.Decode(&a); err != nil {
		return "", err
	}
	var shares []webdavShare
	if err := c.webdavAPI("/webdav", &shares); err != nil {
		return "", err
	}
	if a.Root != "" {
		if !slices.ContainsFunc(shares, func(s webdavShare) bool { return s.Root == a.Root }) {
			return "", fmt.Errorf("no WebDAV share serves %q: webdav_shares lists the roots", a.Root)
		}
		shares = slices.DeleteFunc(shares, func(s webdavShare) bool { return s.Root != a.Root })
	}
	sort.Slice(shares, func(i, j int) bool { return shares[i].Root < shares[j].Root })
	out := map[string]any{"shares": shares, "total": len(shares)}
	if len(shares) == 0 {
		out["note"] = "no WebDAV share runs here: a route whose handler is webdav serves a directory, as docs/webdav.md says"
	}
	return jsonText(out), nil
}

// webdavLockAnswer is a lock as the Admin API answers it.
type webdavLockAnswer struct {
	Root      string     `json:"root"`
	Path      string     `json:"path"`
	Token     string     `json:"token"`
	Depth     string     `json:"depth"`
	Scope     string     `json:"scope"`
	Principal string     `json:"principal"`
	Owner     string     `json:"owner"`
	Expires   *time.Time `json:"expires"`
}

// webdavLocksNow returns the locks held, of the share whose root is root
// when not "", by root and path, as the Admin API answers them.
func (c *Call) webdavLocksNow(root string) ([]webdavLockAnswer, error) {
	return c.a.webdavLocksNow(c.Context, root)
}

// webdavLocksNow is webdavLocksNow on a context, for a propose step, which
// has no Call.
func (a *Assistant) webdavLocksNow(ctx context.Context, root string) ([]webdavLockAnswer, error) {
	path := "/webdav/locks"
	if root != "" {
		path += "?root=" + url.QueryEscape(root)
	}
	var locks []webdavLockAnswer
	if err := a.webdavJSON(ctx, path, &locks); err != nil {
		return nil, err
	}
	sort.SliceStable(locks, func(i, j int) bool {
		if locks[i].Root != locks[j].Root {
			return locks[i].Root < locks[j].Root
		}
		return locks[i].Path < locks[j].Path
	})
	return locks, nil
}

// lockView returns a lock as the model is shown it.
func lockView(l webdavLockAnswer) webdavLock {
	w := webdavLock{Root: l.Root, Path: l.Path, ID: l.Token, Depth: l.Depth, Scope: l.Scope, Principal: l.Principal, Owner: l.Owner}
	if l.Expires != nil {
		w.Expires = l.Expires.Format(time.RFC3339)
	}
	return w
}

// toolWebDAVLocks reads the locks held, a page of them by root and path.
func toolWebDAVLocks(c *Call) (string, error) {
	var a struct {
		Root   string `json:"root"`
		Limit  int    `json:"limit"`
		Offset int    `json:"offset"`
	}
	if err := c.Decode(&a); err != nil {
		return "", err
	}
	if a.Limit < 0 || a.Limit > maxWebDAVLocks {
		return "", fmt.Errorf("limit is 1 to %d", maxWebDAVLocks)
	}
	if a.Offset < 0 {
		return "", errors.New("offset is 0 or more")
	}
	limit := a.Limit
	if limit == 0 {
		limit = defaultWebDAVLocks
	}
	locks, err := c.webdavLocksNow(a.Root)
	if err != nil {
		return "", err
	}
	if a.Root != "" && len(locks) == 0 {
		return jsonText(map[string]any{"locks": []webdavLock{}, "total": 0, "offset": 0,
			"note": "no lock is held on " + a.Root + " now"}), nil
	}
	total := len(locks)
	if a.Offset >= total {
		locks = nil
	} else {
		locks = locks[a.Offset:]
	}
	if len(locks) > limit {
		locks = locks[:limit]
	}
	out := make([]webdavLock, 0, len(locks))
	for _, l := range locks {
		out = append(out, lockView(l))
	}
	return jsonText(map[string]any{"locks": out, "total": total, "offset": a.Offset}), nil
}

// checkLockID returns id, a lock's, checked: a urn:uuid, as fib mints it.
func checkLockID(id string) (string, error) {
	s := strings.TrimSpace(id)
	switch {
	case s == "" || len(s) > maxWebDAVLock:
		return "", fmt.Errorf("each lock is named by its id, as webdav_locks lists it, 1 to %d bytes", maxWebDAVLock)
	case !strings.HasPrefix(s, "urn:uuid:"):
		return "", errors.New("each lock is named by its id, as webdav_locks lists it, as urn:uuid:...")
	case strings.ContainsAny(s, " \t\r\n/<>"):
		return "", errors.New("a lock's id holds no space, slash or angle bracket")
	}
	return s, nil
}
