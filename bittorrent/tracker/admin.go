package tracker

import (
	"errors"
	"net/http"

	fib "github.com/lesismal/fib"
	"github.com/lesismal/fib/bittorrent/metainfo"

	"github.com/lesismal/fit/bittorrent/btadmin"
	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/module/adminapi"
)

// The Admin API's endpoints for the tracker role (I203), which the pages
// call, and which the package adds to the Admin API when it is linked
// (module.RegisterAdmin), under the capability AdminCapability:
//
//	GET    /bittorrent/tracker/stats            the tracker's totals
//	GET    /bittorrent/tracker/torrents         the allow-list's swarms, or a
//	                                            public tracker's by info hash
//	                                            (offset, limit, after);
//	                                            .../{info hash} one torrent's
//	                                            swarm
//	GET    /bittorrent/tracker/passkey?user=    a user's passkey
//
// The tracker's stats are also GET /bittorrent/summary's tracker, which
// package bittorrent/btadmin serves. They run on the request's own
// goroutine, never on a fib worker.

// AdminCapability is the capability GET /node lists the tracker role's
// endpoints under. It is not the role's ID, bittorrent.tracker, which the
// workbench's list of what the binary was built with has beside it.
const AdminCapability = "bittorrent.tracker_api"

func init() {
	btadmin.SetTracker(func(engine *fib.Engine) any {
		if t := Lookup(engine); t != nil {
			if st, err := t.Stats(); err == nil {
				return &st
			}
		}
		return nil
	})
	ep := func(pattern string, h func(t *Role, w http.ResponseWriter, r *http.Request)) module.AdminEndpoint {
		return module.AdminEndpoint{Pattern: pattern, Handler: func(engine *fib.Engine) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if t := Lookup(engine); t != nil {
					h(t, w, r)
					return
				}
				adminapi.WriteError(w, http.StatusNotFound, "the bittorrent.tracker role does not run here")
			})
		}}
	}
	module.RegisterAdmin(module.AdminExtension{Capability: AdminCapability, Endpoints: []module.AdminEndpoint{
		ep("GET /bittorrent/tracker/stats", trackerStats),
		ep("GET /bittorrent/tracker/torrents", trackerTorrents),
		ep("GET /bittorrent/tracker/torrents/{hash}", trackerTorrent),
		ep("GET /bittorrent/tracker/passkey", trackerPasskey),
	}})
}

// adminError answers err, an error of the role's API.
func adminError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, ErrNotRunning) {
		w.Header().Set("Retry-After", "5")
		status = http.StatusServiceUnavailable
	}
	adminapi.WriteError(w, status, err.Error())
}

// trackerStats answers GET /bittorrent/tracker/stats.
func trackerStats(t *Role, w http.ResponseWriter, _ *http.Request) {
	st, err := t.Stats()
	if err != nil {
		adminError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, st)
}

// trackerTorrents answers GET /bittorrent/tracker/torrents.
func trackerTorrents(t *Role, w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, limit, ok := btadmin.Page(w, q, MaxListed, MaxListed)
	if !ok {
		return
	}
	var after *metainfo.InfoHash
	if a := q.Get("after"); a != "" {
		h, ok := config.ParseInfoHash(a)
		if !ok {
			adminapi.WriteError(w, http.StatusBadRequest, "after is not an info hash: 40 hex digits (v1) or 64 (v2)")
			return
		}
		ih := metainfo.InfoHash(h)
		after = &ih
	}
	l, err := t.ListTorrents(offset, limit, after)
	if errors.Is(err, ErrAfterAllowList) {
		adminapi.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		adminError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, map[string]any{"torrents": l.Torrents, "total": l.Total, "offset": offset,
		"source": l.Source, "next": l.Next})
}

// trackerTorrent answers GET /bittorrent/tracker/torrents/{hash}.
func trackerTorrent(t *Role, w http.ResponseWriter, r *http.Request) {
	h, ok := config.ParseInfoHash(r.PathValue("hash"))
	if !ok {
		adminapi.WriteError(w, http.StatusBadRequest, "not an info hash: 40 hex digits (v1) or 64 (v2)")
		return
	}
	st, err := t.Torrent(h)
	if err != nil {
		adminError(w, err)
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, st)
}

// trackerPasskey answers GET /bittorrent/tracker/passkey?user=.
func trackerPasskey(t *Role, w http.ResponseWriter, r *http.Request) {
	user := r.URL.Query().Get("user")
	if user == "" {
		adminapi.WriteError(w, http.StatusBadRequest, "name the user: ?user=")
		return
	}
	k, err := t.Passkey(user)
	if err != nil {
		adminapi.WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	adminapi.WriteJSON(w, http.StatusOK, map[string]string{"user": user, "passkey": k})
}
