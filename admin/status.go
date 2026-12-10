package admin

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/observe"
	"github.com/lesismal/fit/tlsmgr"
)

// Status is GET /status's answer: what fit is doing now, which the config
// does not say. The dashboard reads it.
type Status struct {
	Version     uint64             `json:"version"`
	FitVersion  string             `json:"fit_version"`
	Applied     time.Time          `json:"applied"`
	Source      string             `json:"source"`
	Reloads     reloadsStatus      `json:"reloads"`
	Listeners   []listenerJSON     `json:"listeners"`
	Connections connectionsStatus  `json:"connections"`
	Upstreams   []upstreamStatus   `json:"upstreams"`
	Certs       []certificateState `json:"certificates"`
	// Requests are the requests answered since fit started, when the
	// running config counts them (metrics or telemetry.metrics set;
	// CapStatusRequests).
	Requests *requestsStatus `json:"requests,omitempty"`
	// Admin are the Admin API's own listeners, the API and its encrypted
	// tunnel, when this fit serves the Admin API.
	Admin *AdminListeners `json:"admin,omitempty"`
}

// requestsStatus counts the requests fit answered since it started, on
// every listener and route, those of routes a reload removed included:
// counters that never go back, so that a manager reading them twice has
// what was answered in between, as a rollout's health gate does with the
// share of 5xx.
type requestsStatus struct {
	Total uint64 `json:"total"`
	// Classes counts them by the class of their status: "1xx" to "5xx".
	Classes map[string]uint64 `json:"classes"`
}

type reloadsStatus struct {
	Succeeded uint64 `json:"succeeded"`
	Failed    uint64 `json:"failed"`
}

type connectionsStatus struct {
	Open         int64  `json:"open"`
	Refused      uint64 `json:"refused"`
	PendingBytes int64  `json:"pending_bytes"`
}

type upstreamStatus struct {
	Name     string          `json:"name"`
	InFlight int64           `json:"in_flight"`
	Backends []backendStatus `json:"backends"`
}

type backendStatus struct {
	Address string `json:"address"`
	// Up says the backend is in rotation; ProbedDown that its health
	// check, not failed requests, took it out.
	Up         bool   `json:"up"`
	ProbedDown bool   `json:"probed_down,omitempty"`
	InFlight   int64  `json:"in_flight"`
	Succeeded  uint64 `json:"succeeded"`
	Failed     uint64 `json:"failed"`
}

type certificateState struct {
	Listener string   `json:"listener"`
	Names    []string `json:"names"`
	// Subject and Issuer are the names the certificate and its issuer are
	// called by: their common names, or an organization when one has none.
	Subject   string    `json:"subject,omitempty"`
	Issuer    string    `json:"issuer"`
	Serial    string    `json:"serial"`
	NotBefore time.Time `json:"not_before"`
	NotAfter  time.Time `json:"not_after"`
	// KeyType is the certificate's public key, as "ECDSA P-256".
	KeyType string `json:"key_type,omitempty"`
	// Chain is how many certificates the listener holds for it, the one
	// served and the intermediates after it.
	Chain int `json:"chain,omitempty"`
	// Fingerprint is the SHA-256 of the certificate's DER, in hexadecimal:
	// the workbench matches a configured certificate with the one served by
	// it.
	Fingerprint string `json:"fingerprint,omitempty"`
	// Source says where the certificate comes from: "all" for the config's
	// certificates every TLS listener serves, "listener" for the listener's
	// own files, "acme" for one obtained with ACME, or "on_demand" for one
	// obtained during a handshake. SourceFile is the file for the first two.
	Source     string `json:"source,omitempty"`
	SourceFile string `json:"source_file,omitempty"`
}

// annotateListeners says what the config says of each bound listener: one
// automatic HTTPS made from a config that writes no listeners, whether it
// terminates TLS, the names it obtains certificates for and whether it may
// obtain one during a handshake. A listener the config writes is never
// automatic, even when it is named https.
// annotateListeners 说明配置对每个已绑定监听的描述：是否为自动 HTTPS 为未写监听的配置生成的、是否终止 TLS、为哪些名称
// 获取证书，以及是否可能在握手中获取证书。配置写出的监听永远不算自动，即使名为 https。
func annotateListeners(ls []listenerJSON, cfg *config.Config) {
	if cfg == nil {
		return
	}
	written := make(map[string]bool, len(cfg.Listeners))
	for _, l := range cfg.Listeners {
		written[l.Name] = true
	}
	listeners, _ := cfg.Effective()
	byName := make(map[string]config.Listener, len(listeners))
	for _, l := range listeners {
		byName[l.Name] = l
	}
	for i := range ls {
		l, ok := byName[ls[i].Name]
		if !ok {
			continue
		}
		if !written[ls[i].Name] && (ls[i].Name == config.AutoHTTPSListener || ls[i].Name == config.AutoHTTPListener) {
			ls[i].Auto = true
		}
		if l.TLS != nil {
			ls[i].TLS = true
			ls[i].ACME = slices.Clone(l.TLS.ACME)
			ls[i].OnDemand = l.TLS.OnDemand
		}
	}
}

// Status returns what fit is doing now: the running config's version, its
// listeners and connections, its upstreams and their backends' health,
// and the certificates its listeners serve.
func (cs *Configs) Status() Status {
	cur := cs.Current()
	cfg := cs.CurrentConfig()
	tried, failed := cs.Reloads()
	st := Status{Version: cur.Number, FitVersion: cs.Node().FitVersion, Applied: cur.Applied, Source: cur.Source,
		Reloads: reloadsStatus{Succeeded: tried - failed, Failed: failed}, Admin: cs.adminListeners()}
	st.Listeners = listeners(cs.server.Addrs())
	annotateListeners(st.Listeners, cfg)
	ss := cs.server.Stats()
	st.Connections = connectionsStatus{Open: ss.OpenConns, Refused: ss.ConnsRefused, PendingBytes: ss.PendingBytes}
	st.Upstreams, st.Certs = []upstreamStatus{}, []certificateState{}
	if g := cs.rt.Current(); g != nil {
		defer g.Release()
		if m := g.Metrics; m != nil {
			// The running config counts requests (metrics or
			// telemetry.metrics).
			rs := &requestsStatus{Classes: make(map[string]uint64, len(observe.StatusClasses))}
			for i, n := range m.Totals() {
				rs.Classes[observe.StatusClasses[i]] = n
				rs.Total += n
			}
			st.Requests = rs
		}
		for _, p := range g.Upstreams() {
			u := upstreamStatus{Name: p.Name(), InFlight: p.InFlight(), Backends: []backendStatus{}}
			for _, b := range p.Backends() {
				done, failed := b.Requests()
				u.Backends = append(u.Backends, backendStatus{Address: b.Address, Up: !b.Down(), ProbedDown: b.ProbedDown(),
					InFlight: b.Active(), Succeeded: done - failed, Failed: failed})
			}
			st.Upstreams = append(st.Upstreams, u)
		}
		slices.SortFunc(st.Upstreams, func(a, b upstreamStatus) int { return strings.Compare(a.Name, b.Name) })
		// Where each served certificate comes from: the config entry whose
		// file it is, or the ACME or on-demand TLS that obtained it.
		// 每张所服务证书的来源：其文件所属的配置项，或取得它的 ACME、按需 TLS。
		var srcs *certSourceIndex
		if cfg != nil {
			srcs = cs.certSources(cur.Number, cfg)
		}
		for _, l := range g.Listeners {
			lister, ok := l.Certificates.(certificateLister)
			if !ok {
				continue
			}
			for _, c := range lister.Certificates() {
				if c.Leaf == nil {
					continue
				}
				names := tlsmgr.Names(c.Leaf)
				cert := certificateState{Listener: l.Name, Names: names,
					Subject: tlsmgr.Name(c.Leaf.Subject), Issuer: tlsmgr.Name(c.Leaf.Issuer),
					Serial: c.Leaf.SerialNumber.Text(16), NotBefore: c.Leaf.NotBefore, NotAfter: c.Leaf.NotAfter,
					KeyType: tlsmgr.KeyType(c.Leaf.PublicKey), Chain: len(c.Certificate), Fingerprint: tlsmgr.Fingerprint(c.Leaf)}
				if srcs != nil {
					ref := srcs.source(l.Name, cert.Fingerprint, names)
					cert.Source, cert.SourceFile = ref.Scope, ref.File
				}
				st.Certs = append(st.Certs, cert)
			}
		}
		slices.SortStableFunc(st.Certs, func(a, b certificateState) int {
			if c := strings.Compare(a.Listener, b.Listener); c != 0 {
				return c
			}
			return a.NotAfter.Compare(b.NotAfter)
		})
	}
	return st
}

func (s *Server) status(w http.ResponseWriter, _ *http.Request) {
	st := s.configs.Status()
	w.Header().Set(VersionHeader, strconv.FormatUint(st.Version, 10))
	writeJSON(w, http.StatusOK, st)
}
