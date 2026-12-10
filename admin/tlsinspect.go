package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/lesismal/fit/tlsmgr"
)

// maxInspectCerts is the most certificate pairs one request checks: the
// page checks every configured certificate in one request, and a config
// holds far fewer than this.
const maxInspectCerts = 100

// inspectRequest is POST /tls/inspect's body: the certificate files to read.
type inspectRequest struct {
	Certificates []inspectPair `json:"certificates"`
}

type inspectPair struct {
	CertFile string `json:"cert_file"`
	KeyFile  string `json:"key_file"`
}

// inspectResult is what one pair says, or why it does not load.
type inspectResult struct {
	CertFile string `json:"cert_file"`
	KeyFile  string `json:"key_file"`
	// Details is what the pair holds, when it loads.
	Details *tlsmgr.Details `json:"details,omitempty"`
	Error   string          `json:"error,omitempty"`
}

// inspectCerts answers GET or POST /tls/inspect: what each certificate and
// key file pair says, as the workbench's certificates page shows a configured
// certificate before it is applied. A pair that does not load is answered
// with its error, the others still read; reading a file on the fit host is
// what the config itself does when it applies, and nothing of a key is
// returned but its type.
//
// POST's body is {"certificates":[{cert_file, key_file}, ...]}; GET takes the
// same pairs as repeated cert_file and key_file query fields, in pairs, so
// that a page that may only read can check them too.
func (s *Server) inspectCerts(w http.ResponseWriter, r *http.Request) {
	var pairs []inspectPair
	if r.Method == http.MethodGet {
		q := r.URL.Query()
		certs, keys := q["cert_file"], q["key_file"]
		if len(certs) != len(keys) {
			writeError(w, http.StatusBadRequest, "each cert_file needs its key_file")
			return
		}
		for i := range certs {
			pairs = append(pairs, inspectPair{CertFile: certs[i], KeyFile: keys[i]})
		}
	} else {
		data, ok := s.readBody(w, r, "application/json")
		if !ok {
			return
		}
		var req inspectRequest
		if err := json.Unmarshal(data, &req); err != nil {
			writeError(w, http.StatusBadRequest, "the body: "+err.Error())
			return
		}
		pairs = req.Certificates
	}
	switch {
	case len(pairs) == 0:
		writeError(w, http.StatusBadRequest, "no certificates to check")
		return
	case len(pairs) > maxInspectCerts:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("at most %d certificates at a time", maxInspectCerts))
		return
	}
	out := make([]inspectResult, len(pairs))
	for i, p := range pairs {
		p.CertFile, p.KeyFile = strings.TrimSpace(p.CertFile), strings.TrimSpace(p.KeyFile)
		out[i] = inspectResult{CertFile: p.CertFile, KeyFile: p.KeyFile}
		if p.CertFile == "" || p.KeyFile == "" {
			out[i].Error = "cert_file and key_file are both needed"
			continue
		}
		d, err := tlsmgr.Inspect(p.CertFile, p.KeyFile)
		if err != nil {
			out[i].Error = err.Error()
			continue
		}
		out[i].Details = &d
	}
	writeJSON(w, http.StatusOK, struct {
		Certificates []inspectResult `json:"certificates"`
	}{out})
}
