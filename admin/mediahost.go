package admin

import (
	"net"
	"slices"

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

