package admin

import (
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/module/adminapi"
)

// The header fields the console's proxy sets on the requests it passes to
// the Admin API: the user logged in, and the host the browser addressed,
// for a media preview's subject and the host of its URL. A caller with the
// Admin API's token may set them itself.
const (
	ConsoleUserHeader = adminapi.ConsoleUserHeader
	ConsoleHostHeader = adminapi.ConsoleHostHeader
)

// running returns the running config, an empty one when fit runs none.
func (cs *Configs) running() *config.Config {
	if c := cs.CurrentConfig(); c != nil {
		return c
	}
	return &config.Config{}
}

// graphVersion returns the running graph's version, 0 for none, without
// waiting.
func (cs *Configs) graphVersion() uint64 {
	g := cs.rt.Current()
	if g == nil {
		return 0
	}
	v := g.Version
	g.Release()
	return v
}

// Listeners returns the running config's listeners, with the addresses
// they are bound to, as module.AdminListeners tells them to the endpoints
// module packages add, as the media pages'.
func (h serverHost) Listeners() []module.AdminListener {
	cs := h.s.configs
	bound := map[string]net.Addr{}
	for _, a := range cs.server.Addrs() {
		bound[a.Name] = a.Addr
	}
	g := cs.rt.Current()
	if g == nil {
		return nil
	}
	defer g.Release()
	out := make([]module.AdminListener, 0, len(g.Listeners))
	for _, l := range g.Listeners {
		out = append(out, module.AdminListener{Name: l.Name, Address: l.Address, Bound: bound[l.Name], TLS: l.Certificates != nil,
			Redirect: l.RedirectHTTPS != 0, Protocols: slices.Clone(l.Protocols)})
	}
	return out
}

// GraphVersion returns the running graph's version, 0 for none.
func (h serverHost) GraphVersion() uint64 { return h.s.configs.graphVersion() }

// pageOf reads a page's offset and limit from q, limit def when not given
// and at most max; it answers 400 itself when they are not in range.
func pageOf(w http.ResponseWriter, q url.Values, def, max int) (offset, limit int, ok bool) {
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
			writeError(w, http.StatusBadRequest, p.name+" is not a number in range")
			return 0, 0, false
		}
		*p.to = n
	}
	return offset, limit, true
}
