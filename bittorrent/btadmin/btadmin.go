// Package btadmin is what the BitTorrent roles' Admin API endpoints share:
// GET /bittorrent/summary, which answers for both roles, and the paging of
// their lists. Package bittorrent and package bittorrent/tracker import it
// and give it what it reads of each (SetClient, SetTracker), so that it is
// linked with either role and imports neither: a fit built with only one
// of them still answers the summary, with the other's part null.
package btadmin

import (
	"net/http"
	"net/url"
	"strconv"

	fib "github.com/lesismal/fib"

	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/module/adminapi"
)

// GET /bittorrent/summary (I206): the BitTorrent roles of this fit in one
// small answer, for a manager's view of its members' torrents. It answers
// 200 whether the roles run or not, so that the manager tells a member
// without them from one it cannot read:
//
//	{"client": null | {"running", "listen", "torrents", "states",
//	  "download_rate", "upload_rate", "downloaded", "uploaded", "size",
//	  "completed", "peers", "errors", "publish": [{"name", "torrents",
//	  "pending", "error"}]},
//	 "tracker": null | the tracker's stats}
//
// listen is the address the client takes peers on, TCP and UDP, which the
// manager gives the members a distribution adds a torrent on as their
// peers. The publish entries are the first MaxSummaryPublish by name.

// SummaryCapability is the capability GET /node lists GET
// /bittorrent/summary under.
const SummaryCapability = "bittorrent.summary"

// MaxSummaryPublish bounds the publish entries the summary lists: the
// config allows 64.
const MaxSummaryPublish = 64

// ClientSummary is the client role's part of the summary.
type ClientSummary struct {
	// Running says the role runs a client now.
	Running bool   `json:"running"`
	Listen  string `json:"listen,omitempty"`
	// Torrents counts the torrents of the role's list, States them by
	// state (bittorrent.States).
	Torrents int            `json:"torrents"`
	States   map[string]int `json:"states"`
	// The sums over the torrents listed: rates in bytes a second, bytes
	// downloaded and uploaded since each was added to the running client,
	// their sizes and the bytes they have, the peers connected, and how
	// many have an error.
	DownloadRate float64 `json:"download_rate"`
	UploadRate   float64 `json:"upload_rate"`
	Downloaded   int64   `json:"downloaded"`
	Uploaded     int64   `json:"uploaded"`
	Size         int64   `json:"size"`
	Completed    int64   `json:"completed"`
	Peers        int     `json:"peers"`
	Errors       int     `json:"errors"`
	// Publish are the publish entries, each with its torrents' count.
	Publish []PublishSummary `json:"publish"`
}

// PublishSummary is a publish entry in the summary.
type PublishSummary struct {
	Name     string `json:"name"`
	Torrents int    `json:"torrents"`
	Pending  int    `json:"pending"`
	Error    string `json:"error,omitempty"`
}

// Summary is GET /bittorrent/summary's answer. Tracker is the tracker's
// stats, a tracker.Stats.
type Summary struct {
	Client  *ClientSummary `json:"client"`
	Tracker any            `json:"tracker"`
}

// What the roles' packages give the summary, set from their init: nil while
// a role's package is not linked.
var (
	clientOf  func(engine *fib.Engine) *ClientSummary
	trackerOf func(engine *fib.Engine) any
)

// SetClient has the summary read the client role's part with f, which
// returns nil while the role does not run on engine. Package bittorrent
// calls it from its init.
func SetClient(f func(engine *fib.Engine) *ClientSummary) { clientOf = f }

// SetTracker has the summary read the tracker's stats with f, which
// returns nil, untyped, while the role does not run on engine or cannot
// tell them. Package bittorrent/tracker calls it from its init.
func SetTracker(f func(engine *fib.Engine) any) { trackerOf = f }

func init() {
	module.RegisterAdmin(module.AdminExtension{
		Capability: SummaryCapability,
		Endpoints:  []module.AdminEndpoint{{Pattern: "GET /bittorrent/summary", Handler: summaryHandler}},
	})
}

// summaryHandler answers GET /bittorrent/summary for the fit whose engine
// is engine.
func summaryHandler(engine *fib.Engine) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		var out Summary
		if clientOf != nil {
			out.Client = clientOf(engine)
		}
		if trackerOf != nil {
			out.Tracker = trackerOf(engine)
		}
		adminapi.WriteJSON(w, http.StatusOK, out)
	})
}

// Page reads a page's offset and limit from q, limit def when not given and
// at most max; it answers 400 itself when they are not in range.
func Page(w http.ResponseWriter, q url.Values, def, max int) (offset, limit int, ok bool) {
	offset, limit = 0, def
	for _, p := range []struct {
		name string
		to   *int
		max  int
	}{{"offset", &offset, -1}, {"limit", &limit, max}} {
		v := q.Get(p.name)
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || p.max >= 0 && (n < 1 || n > p.max) {
			adminapi.WriteError(w, http.StatusBadRequest, p.name+" is not a number in range")
			return 0, 0, false
		}
		*p.to = n
	}
	return offset, limit, true
}
