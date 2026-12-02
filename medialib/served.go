package medialib

import "github.com/lesismal/fib"

// servedStats is what SetServedStats set: handler/vod's Stats.
var servedStats func(engine *fib.Engine) any

// SetServedStats sets what ServedStats returns: handler/vod calls it in its
// init, so that the Admin API's media stats count what the vod handlers
// served without linking them. It is called before main, never after.
func SetServedStats(fn func(engine *fib.Engine) any) { servedStats = fn }

// ServedStats returns what the vod handlers of engine served, by library,
// for GET /media/stats: an empty list when none runs, or when the fit was
// built without the vod handler.
func ServedStats(engine *fib.Engine) any {
	if servedStats == nil {
		return []struct{}{}
	}
	return servedStats(engine)
}
