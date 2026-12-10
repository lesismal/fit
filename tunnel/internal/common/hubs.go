package common

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/lesismal/fit/config"
)

// HubReq is a hub a node or proxy links to, as its pages send it to
// add or change one. A token or password left empty stays as it was; one
// given replaces the other.
type HubReq struct {
	Name         string        `json:"name"`
	Endpoints    []EndpointReq `json:"endpoints"`
	Token        string        `json:"token"`
	Password     string        `json:"password"`
	BodyPassword string        `json:"body_password"`
	PoolSize     int           `json:"pool_size"`
	Pin          string        `json:"pin"`
	QUICInsecure bool          `json:"quic_insecure"`
	// QUICPin is Pin's old name, taken when Pin is empty.
	QUICPin string `json:"quic_pin"`
}

// EndpointReq is one of a hub's addresses, as the pages send it.
type EndpointReq struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Enabled  bool   `json:"enabled"`
	// Links is how many of the uplink's links dial this endpoint, 0 to
	// leave the count to pool_size.
	Links int `json:"links"`
}

// address is the endpoint's address with its scheme: host:port for tcp;
// "" for none. An address the config would refuse is refused here, one with
// a query, a fragment or a user among them: nothing in an address says how
// the hub's certificate is checked.
func (e EndpointReq) address() (string, error) {
	a := strings.TrimSpace(e.Address)
	if a == "" {
		return "", nil
	}
	if !strings.Contains(a, "://") {
		switch e.Protocol {
		case config.TunnelWS, config.TunnelWSS, config.TunnelH2, config.TunnelH2C:
			if !strings.Contains(a, "/") {
				a += config.DefaultTunnelWSPath
			}
			a = e.Protocol + "://" + a
		case config.TunnelQUIC, config.TunnelTLS, config.TunnelKCP:
			a = e.Protocol + "://" + a
		}
	}
	if msg := config.CheckTunnelEndpoint(a); msg != "" {
		return "", BadRequest(msg)
	}
	return a, nil
}

// uplinkName is an uplink's name as config.TunnelUplink.HubName has it,
// of the JSON of one.
func uplinkName(raw json.RawMessage) string {
	var u struct {
		Name      string `json:"name"`
		Endpoints []struct {
			Address string `json:"address"`
		} `json:"endpoints"`
	}
	_ = json.Unmarshal(raw, &u)
	c := config.TunnelUplink{Name: u.Name}
	for _, e := range u.Endpoints {
		c.Endpoints = append(c.Endpoints, config.TunnelEndpoint{Address: e.Address})
	}
	return c.HubName()
}

// EditHub changes the member's hubs: it adds req when name is "", and
// otherwise changes the one named name to req, keeping what req leaves out:
// its passwords when empty, unless clearBody, and every setting the pages do
// not show.
func EditHub(m Member, name string, req HubReq, clearBody bool) error {
	var hubs []json.RawMessage
	if err := m.Get("hubs", &hubs); err != nil {
		return err
	}
	i := -1
	if name != "" {
		i = slices.IndexFunc(hubs, func(raw json.RawMessage) bool { return uplinkName(raw) == name })
		if i < 0 {
			return BadRequest("no hub named " + name)
		}
	}
	u := Member{}
	if i >= 0 {
		if err := json.Unmarshal(hubs[i], &u); err != nil {
			return err
		}
	}
	var eps []map[string]any
	for _, e := range req.Endpoints {
		a, err := e.address()
		if err != nil {
			return err
		}
		if a != "" {
			ep := map[string]any{"address": a}
			if e.Links > 0 {
				ep["links"] = e.Links
			}
			if !e.Enabled {
				ep["disabled"] = true
			}
			eps = append(eps, ep)
		}
	}
	if len(eps) == 0 {
		return BadRequest("a hub needs an address")
	}
	set := func(k string, v any) error { return u.Set(k, v) }
	if err := set("name", strings.TrimSpace(req.Name)); err != nil {
		return err
	}
	if err := set("endpoints", eps); err != nil {
		return err
	}
	// A token replaces the password, and the password a token.
	switch {
	case req.Token != "":
		if err := set("token", strings.TrimSpace(req.Token)); err != nil {
			return err
		}
		delete(u, "password")
	case req.Password != "":
		if err := set("password", req.Password); err != nil {
			return err
		}
		delete(u, "token")
	}
	switch {
	case req.BodyPassword != "":
		if err := set("body_password", req.BodyPassword); err != nil {
			return err
		}
	case clearBody:
		delete(u, "body_password")
	}
	if err := set("pool_size", req.PoolSize); err != nil {
		return err
	}
	// pin was quic_pin.
	delete(u, "quic_pin")
	pin := req.Pin
	if pin == "" {
		pin = req.QUICPin
	}
	if err := set("pin", strings.TrimSpace(pin)); err != nil {
		return err
	}
	if err := set("quic_insecure", req.QUICInsecure); err != nil {
		return err
	}
	_, pw := u["password"]
	if _, tok := u["token"]; !tok && !pw {
		return BadRequest("a hub needs the token it issued for this member, or its password")
	}
	data, err := json.Marshal(u)
	if err != nil {
		return err
	}
	newName := uplinkName(data)
	for j, raw := range hubs {
		if j != i && uplinkName(raw) == newName {
			return BadRequest("a hub named " + newName + " exists")
		}
	}
	if i >= 0 {
		hubs[i] = data
	} else {
		hubs = append(hubs, data)
	}
	return m.Set("hubs", hubs)
}

// DeleteHub removes the hub named name from the member's hubs.
func DeleteHub(m Member, name string) error {
	var hubs []json.RawMessage
	if err := m.Get("hubs", &hubs); err != nil {
		return err
	}
	i := slices.IndexFunc(hubs, func(raw json.RawMessage) bool { return uplinkName(raw) == name })
	if i < 0 {
		return BadRequest("no hub named " + name)
	}
	return m.Set("hubs", slices.Delete(hubs, i, i+1))
}
