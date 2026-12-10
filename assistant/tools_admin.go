package assistant

import (
	"encoding/json"

	"github.com/lesismal/fit/config"
)

// The Admin API tools (I254): the API's own listener and its encrypted
// tunnel, and the tokens programs carry. They read GET /admin-api and
// GET /api-tokens, in process, as the workbench's API tokens page does; no
// token's secret is ever readable, since fit keeps only hashes, and the
// tunnel's settings, which the page changes and applies at once, are the
// person's to change, not the assistant's.

// GroupAdmin is the Admin API tools' group.
const GroupAdmin = "admin"

// adminTools returns the Admin API's read tools.
func adminTools() []*Tool {
	return []*Tool{
		{Name: "admin_api", Group: GroupAdmin, Level: config.AssistantRead,
			Description: "The Admin API's own listeners: the API's address (admin.address), the address it bound, whether it serves TLS and whether it asks every request for a token; and its encrypted tunnel (admin.tunnel): whether it is on, its listen and bound addresses, its certificate source (admin, own or self, with the files for own, and a self-signed certificate's SHA-256 fingerprint), a client CA, its connection limit, whether its settings come from admin.tunnel, the store or memory, and its error, if any. The tunnel forwards to the API and checks the API's token first, so that the API itself can stay on loopback; the page's API tokens page enables and changes it, and programs send the token as Authorization: Bearer to the tunnel.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{}}`),
			Run:         toolAdminAPI},
		{Name: "admin_tokens", Group: GroupAdmin, Level: config.AssistantRead,
			Description: "The Admin API's tokens: each one's name, note, id, creation and expiry time, whether it has expired, and when and from where it was last used; whether a store keeps them, whether admin.token_file's token is accepted too, and whether every request must carry one. Never a token itself: fit keeps only hashes, and a token is shown once when it is issued.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{}}`),
			Run:         toolAdminTokens},
	}
}

// adminListenerView is GET /admin-api's answer.
type adminListenerView struct {
	API struct {
		Address   string `json:"address"`
		Bound     string `json:"bound,omitempty"`
		TLS       bool   `json:"tls,omitempty"`
		TokenFile bool   `json:"token_file,omitempty"`
		Enforced  bool   `json:"enforced"`
	} `json:"api"`
	Tunnel struct {
		Enabled      bool   `json:"enabled"`
		Address      string `json:"address,omitempty"`
		Bound        string `json:"bound,omitempty"`
		Cert         string `json:"cert,omitempty"`
		CertFile     string `json:"cert_file,omitempty"`
		KeyFile      string `json:"key_file,omitempty"`
		ClientCAFile string `json:"client_ca_file,omitempty"`
		MaxConns     int    `json:"max_conns,omitempty"`
		Source       string `json:"source,omitempty"`
		Running      bool   `json:"running"`
		Fingerprint  string `json:"fingerprint,omitempty"`
		Error        string `json:"error,omitempty"`
	} `json:"tunnel"`
	Store bool `json:"store"`
}

// adminTokenView is a token as GET /api-tokens answers it.
type adminTokenView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Note      string `json:"note,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
	Expired   bool   `json:"expired"`
	LastUsed  int64  `json:"last_used,omitempty"`
	LastAddr  string `json:"last_addr,omitempty"`
}

// toolAdminAPI reads the API's listeners and its tunnel. The API's own
// address is admin.address, which the tools never send to a model: its
// listener is reported by whether it serves TLS and asks for a token, not
// where it is.
func toolAdminAPI(c *Call) (string, error) {
	var v adminListenerView
	if err := c.a.apiGet(c.Context, "/admin-api", &v); err != nil {
		return "", err
	}
	v.API.Address, v.API.Bound = "", ""
	return jsonText(v), nil
}

// toolAdminTokens reads the API's tokens, never their secrets.
func toolAdminTokens(c *Call) (string, error) {
	var v struct {
		Tokens    []adminTokenView `json:"tokens"`
		Store     bool             `json:"store"`
		TokenFile bool             `json:"token_file"`
		Enforced  bool             `json:"enforced"`
	}
	if err := c.a.apiGet(c.Context, "/api-tokens", &v); err != nil {
		return "", err
	}
	return jsonText(v), nil
}
