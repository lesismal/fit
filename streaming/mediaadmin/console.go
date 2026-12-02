package mediaadmin

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	fibhttp "github.com/lesismal/fib/http"

	"github.com/lesismal/fit/app/console"
	"github.com/lesismal/fit/medialib"
	"github.com/lesismal/fit/module"
)

// The media pages' additions to admin.console (module.RegisterConsole): an
// upload's PATCH, whose body streams to the library's file pool, and the
// origins of the listeners serving vod and hls routes, which a preview
// plays from, in the pages' Content-Security-Policy.

// consoleMedia is what the media pages add to a console.
type consoleMedia struct {
	host module.AdminHost
	// origins is what the pages' Content-Security-Policy adds for the
	// media routes a preview plays from, read again while reading is set.
	origins atomic.Pointer[mediaOrigins]
	reading atomic.Bool
}

// newConsole returns what the media pages add to the console whose Admin
// API host is.
func newConsole(host module.AdminHost) module.ConsoleAddition {
	cs := &consoleMedia{host: host}
	cs.origins.Store(loadOrigins(host, graphVersion(host)))
	return module.ConsoleAddition{
		Routes:     func(api *console.API) { api.HandlePrefix("PATCH", "/api/media/library/", cs.uploadChunk) },
		StreamBody: uploadPatch,
		Sources:    cs.sources,
	}
}

// graphVersion returns the running graph's version, 0 for none, without
// waiting.
func graphVersion(host module.AdminHost) uint64 {
	if lh, ok := host.(module.AdminListeners); ok {
		return lh.GraphVersion()
	}
	return 0
}

// sources is the console's Options.Sources: the origins of the listeners
// serving vod and hls routes, for the console's Host. It runs on a fib
// worker and never waits: the listeners are read when the console starts,
// and again on a goroutine of their own, one at a time, once the running
// graph is found changed; the responses until then have those read before.
func (cs *consoleMedia) sources(r *http.Request) []string {
	cur := cs.origins.Load()
	if v := graphVersion(cs.host); cur.version != v && cs.reading.CompareAndSwap(false, true) {
		go func() {
			defer cs.reading.Store(false)
			cs.origins.Store(loadOrigins(cs.host, graphVersion(cs.host)))
		}()
	}
	out := make([]string, 0, len(cur.listeners))
	for _, l := range cur.listeners {
		if o := l.origin(r.Host); !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}

// uploadChunkTimeout bounds how long the body of an upload's PATCH may take
// to arrive through the console, in place of the console's own read
// timeout: the workbench sends pieces of some megabytes.
const uploadChunkTimeout = 10 * time.Minute

// uploadPath splits the path of an upload's PATCH, under the admin module,
// /media/library/{name}/uploads/{id}, into the library's name and the
// upload's ID.
func uploadPath(p string) (name, id string, ok bool) {
	rest, ok := strings.CutPrefix(p, "/media/library/")
	if !ok {
		return "", "", false
	}
	name, rest, ok = strings.Cut(rest, "/")
	if !ok || name == "" {
		return "", "", false
	}
	id, ok = strings.CutPrefix(rest, "uploads/")
	return name, id, ok && id != "" && !strings.Contains(id, "/")
}

// uploadPatch is the console's Options.StreamBody, given the method and
// the path under the admin module: an upload's PATCH streams.
func uploadPatch(method, p string) bool {
	if method != http.MethodPatch {
		return false
	}
	_, _, up := uploadPath(p)
	return up
}

// uploadChunk answers PATCH /api/media/library/{name}/uploads/{id} on the
// console: its body, which streams, written at Upload-Offset as it
// arrives, on the library's file pool, the body held while each piece is
// written. It never blocks the worker: the answer goes from the pool once
// the body has ended and its last piece is written.
func (cs *consoleMedia) uploadChunk(r *console.Request) {
	name, id, ok := uploadPath(strings.TrimPrefix(r.Path, "/api"))
	if !ok {
		_ = console.Error(r.Context, http.StatusNotFound, "no such endpoint")
		return
	}
	l := medialib.Lookup(cs.host.Engine(), name)
	if l == nil {
		_ = console.Error(r.Context, http.StatusNotFound, "no media library named "+strconv.Quote(name)+" runs here")
		return
	}
	off, ok := uploadOffset(r.Request.Header)
	if !ok {
		_ = console.Error(r.Context, http.StatusBadRequest, "the request needs Upload-Offset, where the body goes in the file")
		return
	}
	c, err := l.WriteUpload(id, off)
	if err != nil {
		info, _ := l.Upload(id)
		answerFile(r.Context, info, err)
		return
	}
	user := r.User
	// A body declared longer than the upload gives it up before LimitBody
	// answers 413, as a client that reads the answer may look for the
	// upload at once, and finds it gone, as the API's PATCH has it.
	n := c.Remaining()
	over := r.Request.ContentLength > n
	if over {
		c.Abort(medialib.ErrTooLarge)
	}
	if err := r.Context.LimitBody(n); err != nil {
		// Answered 413: the upload is given up, here when the body is of
		// no declared length and already longer.
		if !over {
			c.Abort(medialib.ErrTooLarge)
		}
		cs.host.Audit(user, "media.upload", map[string]any{"library": name, "id": id}, medialib.ErrTooLarge)
		return
	}
	_ = r.Context.SetReadDeadline(time.Now().Add(uploadChunkTimeout))
	// The answer goes once the last piece is written, after the body's
	// last call: the request is held until then.
	r.Context.Retain()
	done := func(info medialib.UploadInfo, err error) {
		defer r.Context.Release()
		args := map[string]any{"library": name, "id": info.ID, "path": info.Path, "size": info.Size}
		switch {
		case info.Complete && err == nil:
			cs.host.Audit(user, "media.upload", args, nil)
		case errors.Is(err, medialib.ErrTooLarge), errors.Is(err, medialib.ErrNoSpace), errors.Is(err, medialib.ErrExists):
			cs.host.Audit(user, "media.upload", args, err)
		}
		answerFile(r.Context, info, err)
	}
	r.Context.OnBody(func(data []byte, fin bool, err error) {
		c.Write(data, fin, err, r.Context.HoldBody, done)
	})
}

// setUploadHeaders sets an upload's offset and length in h.
func setUploadHeaders(h http.Header, info medialib.UploadInfo) {
	h.Set(uploadOffsetHeader, strconv.FormatInt(info.Offset, 10))
	h.Set(uploadLengthHeader, strconv.FormatInt(info.Size, 10))
}

// answerFile answers a console's upload write with info, or err, and the
// upload's offset and length while it is under way.
func answerFile(c *fibhttp.Context, info medialib.UploadInfo, err error) {
	if info.ID != "" && !errors.Is(err, medialib.ErrTooLarge) {
		setUploadHeaders(c.Header(), info)
	}
	if err != nil {
		status := fileStatus(err)
		if status == http.StatusServiceUnavailable || errors.Is(err, medialib.ErrUploadBusy) {
			c.Header().Set("Retry-After", "1")
		}
		_ = console.Error(c, status, err.Error())
		return
	}
	_ = console.WriteJSON(c, http.StatusOK, info)
}
