package admin

import (
	"strings"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/tlsmgr"
)

// certRef is where a certificate a listener serves comes from: the config's
// certificates every TLS listener serves, a listener's own files, or ACME.
type certRef struct {
	// Scope is "all", "listener", "acme" or "on_demand"; empty when the
	// certificate matches none of them.
	Scope string
	// File is the certificate file of the config entry, for "all" and
	// "listener".
	File string
}

// certSourceIndex matches a served certificate with the config entry it
// comes from, by the certificate's SHA-256, for one config version.
type certSourceIndex struct {
	version uint64
	// global holds the config's certificates, which every TLS listener
	// serves after its own.
	global map[string]certRef
	// own holds each listener's own certificates.
	own map[string]map[string]certRef
	// tls holds each effective listener's TLS settings, the names ACME is
	// asked for and on-demand TLS included.
	tls map[string]*config.TLS
}

// certSources returns the index of version's certificates, built the first
// time it is asked for that version: a reload, which is how a changed
// certificate file is picked up, makes another version. Reading the files
// once per version is what it costs; a served certificate's fingerprint is
// then matched against it without touching the disk.
func (cs *Configs) certSources(version uint64, cfg *config.Config) *certSourceIndex {
	cs.certSrcMu.Lock()
	defer cs.certSrcMu.Unlock()
	if cs.certSrc != nil && cs.certSrc.version == version {
		return cs.certSrc
	}
	idx := &certSourceIndex{version: version, global: map[string]certRef{}, own: map[string]map[string]certRef{},
		tls: map[string]*config.TLS{}}
	if cfg != nil {
		// The config's certificates: every TLS listener serves them,
		// automatic HTTPS listeners included.
		// 配置自身的证书：每个 TLS 监听都会提供，含自动 HTTPS 生成的监听。
		for _, cc := range cfg.Certificates {
			if cc.Disabled {
				continue
			}
			if d, err := tlsmgr.Inspect(cc.CertFile, cc.KeyFile); err == nil {
				idx.global[d.Fingerprint] = certRef{Scope: "all", File: cc.CertFile}
			}
		}
		// A disabled listener is not served, and a listener whose tls is
		// empty may have got ACME names from automatic HTTPS: Effective is
		// what the runtime compiled.
		// 停用的监听不提供服务；tls 为空的监听可能已由自动 HTTPS 加入 ACME 名称：Effective 即运行时编译的配置。
		listeners, _ := cfg.Effective()
		for _, l := range listeners {
			if l.TLS == nil {
				continue
			}
			idx.tls[l.Name] = l.TLS
			for _, cc := range l.TLS.Certificates {
				if cc.Disabled {
					continue
				}
				if d, err := tlsmgr.Inspect(cc.CertFile, cc.KeyFile); err == nil {
					if idx.own[l.Name] == nil {
						idx.own[l.Name] = map[string]certRef{}
					}
					idx.own[l.Name][d.Fingerprint] = certRef{Scope: "listener", File: cc.CertFile}
				}
			}
		}
	}
	cs.certSrc = idx
	return idx
}

// source returns where the certificate with fingerprint, served for names on
// listener, comes from: the listener's own file first, then the config's,
// then the ACME or on-demand TLS that obtained it.
func (idx *certSourceIndex) source(listener, fingerprint string, names []string) certRef {
	if m := idx.own[listener]; m != nil {
		if ref, ok := m[fingerprint]; ok {
			return ref
		}
	}
	if ref, ok := idx.global[fingerprint]; ok {
		return ref
	}
	t := idx.tls[listener]
	if t == nil {
		return certRef{}
	}
	if t.OnDemand {
		// A certificate for one of the names ACME is asked for came from
		// ACME; any other was obtained during the handshake.
		// 为 ACME 所列名称取得的证书来自 ACME；其他名称的证书是在握手中按需取得的。
		for _, name := range names {
			if acmeNames(t.ACME, name) {
				return certRef{Scope: "acme"}
			}
		}
		return certRef{Scope: "on_demand"}
	}
	if len(t.ACME) > 0 {
		return certRef{Scope: "acme"}
	}
	return certRef{}
}

// acmeNames reports whether names holds name, as host names: in lower case,
// without a trailing dot.
func acmeNames(names []string, name string) bool {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	for _, n := range names {
		if strings.ToLower(strings.TrimSuffix(n, ".")) == name {
			return true
		}
	}
	return false
}
