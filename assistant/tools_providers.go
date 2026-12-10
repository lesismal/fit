package assistant

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lesismal/fit/config"
)

// The providers tool (I252). Providers merge listeners, routes, upstreams
// and services into the config from Docker containers' labels, a Consul
// catalog or KV, etcd keys and a Kubernetes cluster's Gateway API and
// Ingresses: what the config writes wins over every provider, and a
// provider over those listed after it. GET /config/effective says where
// each member and element came from, and what a provider provided that
// the config left out because its name was taken; this tool hands that to
// the model, which is what answers why a route a container labels is not
// being served.
const (
	// maxSources bounds the paths handed to the model, the first of the
	// config's order.
	maxSources = 400
	// maxShadowed bounds the shadowed elements.
	maxShadowed = 100
)

// providerSource is where an element of the effective config came from.
type providerSource struct {
	Path   string `json:"path"`
	Source string `json:"source"`
	From   string `json:"from,omitempty"`
}

// shadowedElement is a provider's element the effective config leaves out.
type shadowedElement struct {
	Source string `json:"source"`
	From   string `json:"from"`
	Name   string `json:"name"`
	By     string `json:"by"`
}

// providerTools returns the provider tools.
func providerTools() []*Tool {
	return []*Tool{
		{Name: "config_sources", Group: GroupConfig, Level: config.AssistantRead,
			Description: "Where the effective config's members and elements came from (GET /config/effective's sources and shadowed): providers merge listeners, routes, upstreams and services into the config from Docker labels, a Consul catalog or KV, etcd keys and Kubernetes Gateways and Ingresses, the config's own wins over every provider, and a provider over those after it. Each entry's path is a JSON pointer into the effective config, its source the provider or the base (file, store, admin, console, cluster), and its from the pointer in what the provider provided; shadowed lists a provider's elements left out because a source before it took the name, with that source (by). Read the effective config itself with config_get source=effective.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{}}`),
			Run:         toolConfigSources},
	}
}

// effectiveSources is GET /config/effective's answer, in part.
type effectiveSources struct {
	Version    uint64            `json:"version"`
	Precedence []string          `json:"precedence"`
	Sources    []providerSource  `json:"sources"`
	Shadowed   []shadowedElement `json:"shadowed"`
}

// toolConfigSources reads where the effective config came from.
func toolConfigSources(c *Call) (string, error) {
	body, err := c.a.apiJSON(c.Context, "GET", "/config/effective", "", nil)
	if err != nil {
		return "", err
	}
	var e effectiveSources
	if err := json.Unmarshal(body, &e); err != nil {
		return "", errors.New("the effective config is not JSON")
	}
	out := map[string]any{"version": e.Version, "precedence": e.Precedence}
	total := len(e.Sources)
	if total > maxSources {
		e.Sources = e.Sources[:maxSources]
		out["more"] = fmt.Sprintf("%d more paths are not shown", total-maxSources)
	}
	if e.Sources == nil {
		e.Sources = []providerSource{}
	}
	out["sources"] = e.Sources
	out["total"] = total
	if len(e.Shadowed) > 0 {
		if len(e.Shadowed) > maxShadowed {
			e.Shadowed = e.Shadowed[:maxShadowed]
		}
		out["shadowed"] = e.Shadowed
	}
	if len(e.Precedence) == 1 {
		out["note"] = "no provider is configured: every part of the config is the base's, as config_get source=effective shows it"
	}
	return jsonText(out), nil
}
