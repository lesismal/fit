// Package mediaadmin is the Admin API's endpoints for the workbench's media
// pages: the media libraries and their files (/media/library/...), the
// media_auth policies (/media/auth/...), previews and stats (/media/preview,
// /media/stats), and the streaming role's channels and push targets
// (/streaming/...), under the capability media; and what the pages add to
// admin.console, an upload's streamed PATCH and the origins media plays from.
//
// The streaming role's package imports it, so that it is linked with the
// media roles and package admin links none of them (docs/decisions/038). It
// reads the vod and media_tokens routes' params as JSON, and the vod
// handlers' counts through medialib.ServedStats, so that it links neither
// handler.
package mediaadmin

import (
	"net/http"

	"github.com/lesismal/fit/medialib"
	"github.com/lesismal/fit/module"
)

// Capability is the capability GET /node lists for the endpoints.
const Capability = "media"

func init() {
	module.RegisterAdmin(module.AdminExtension{Capability: Capability, Endpoints: endpoints()})
	module.RegisterConsole(module.ConsoleExtension{Name: Capability, New: newConsole})
}

// server serves the endpoints on an Admin API's host.
type server struct{ host module.AdminHost }

// endpoint is the endpoint pattern that h serves.
func endpoint(pattern string, h func(s *server, w http.ResponseWriter, r *http.Request)) module.AdminEndpoint {
	return module.AdminEndpoint{Pattern: pattern, Serve: func(host module.AdminHost) http.Handler {
		s := &server{host: host}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h(s, w, r) })
	}}
}

func endpoints() []module.AdminEndpoint {
	return []module.AdminEndpoint{
		endpoint("GET /media/library", (*server).libraries),
		endpoint("GET /media/library/{name}", (*server).libraryPage),
		endpoint("GET /media/library/{name}/items/{id...}", (*server).libraryItem),
		endpoint("POST /media/library/{name}/rescan", (*server).rescan),
		endpoint("GET /media/library/{name}/uploads", (*server).listUploads),
		endpoint("POST /media/library/{name}/uploads", (*server).createUpload),
		endpoint("GET /media/library/{name}/uploads/{id}", (*server).getUpload),
		endpoint("PATCH /media/library/{name}/uploads/{id}", (*server).patchUpload),
		endpoint("DELETE /media/library/{name}/uploads/{id}", (*server).cancelUpload),
		endpoint("GET /media/library/{name}/dirs", (*server).libraryDirs),
		endpoint("GET /media/library/{name}/usage", (*server).itemUsage),
		endpoint("POST /media/library/{name}/rename", changeItem(medialib.OpRename)),
		endpoint("POST /media/library/{name}/move", changeItem(medialib.OpMove)),
		endpoint("POST /media/library/{name}/delete", changeItem(medialib.OpDelete)),
		endpoint("GET /media/library/{name}/sidecar", (*server).getSidecar),
		endpoint("PUT /media/library/{name}/sidecar", (*server).putSidecar),
		endpoint("POST /media/preview", (*server).preview),
		endpoint("GET /media/auth", (*server).mediaAuth),
		endpoint("GET /media/auth/{policy}/sessions", (*server).authSessions),
		endpoint("POST /media/auth/{policy}/sessions/end", (*server).endSession),
		endpoint("POST /media/auth/{policy}/rotate", (*server).rotateKeys),
		endpoint("POST /media/auth/{policy}/urls", (*server).testURL),
		endpoint("GET /media/stats", (*server).mediaStats),
		endpoint("GET /streaming/channels", (*server).listChannels),
		endpoint("GET /streaming/channels/{name...}", (*server).getChannel),
		endpoint("POST /streaming/channels/{name...}", (*server).channelAction),
		endpoint("GET /streaming/push", (*server).listPush),
		endpoint("POST /streaming/push/{name...}", (*server).pushAction),
	}
}
