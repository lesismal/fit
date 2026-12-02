package cache

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/module/adminapi"
)

// The capabilities the Admin API lists for the cache in GET /node.
const (
	// Capability: GET /cache and POST /cache/purge.
	Capability = "cache"
	// CapabilityPrefix: POST /cache/purge takes "prefixes".
	CapabilityPrefix = "cache.prefix"
)

func init() {
	module.RegisterAdmin(module.AdminExtension{
		Capability: Capability,
		Endpoints: []module.AdminEndpoint{
			{Pattern: "GET /cache", Serve: func(module.AdminHost) http.Handler { return http.HandlerFunc(serveZones) }},
			{Pattern: "POST /cache/purge", Serve: func(host module.AdminHost) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { servePurge(w, r, host.MaxBody()) })
			}},
		},
	})
	module.RegisterAdmin(module.AdminExtension{Capability: CapabilityPrefix})
	module.RegisterDriftCheck(func(cfg *config.Config) []module.DriftDifference { return checkZones(cfg, Zones()) })
}

// purgeRequest is the body of POST /cache/purge.
type purgeRequest struct {
	Zone     string   `json:"zone"`
	URLs     []string `json:"urls"`
	Prefixes []string `json:"prefixes"`
	Tags     []string `json:"tags"`
	All      bool     `json:"all"`
}

// serveZones answers GET /cache: what each cache zone keeps.
func serveZones(w http.ResponseWriter, _ *http.Request) {
	adminapi.WriteJSON(w, http.StatusOK, Zones())
}

// servePurge answers POST /cache/purge, which removes responses a cache
// zone keeps: by URL, by URL prefix, by tag, or all of them. Its body is at
// most limit bytes.
func servePurge(w http.ResponseWriter, r *http.Request, limit int64) {
	data, ok := adminapi.ReadBody(w, r, limit, "application/json")
	if !ok {
		return
	}
	var req purgeRequest
	if err := json.Unmarshal(data, &req); err != nil {
		adminapi.WriteError(w, http.StatusBadRequest, "the body: "+err.Error())
		return
	}
	if len(req.URLs) == 0 && len(req.Prefixes) == 0 && len(req.Tags) == 0 && !req.All {
		adminapi.WriteError(w, http.StatusBadRequest, "name urls, prefixes, tags, or all")
		return
	}
	n, err := PurgeBy(req.Zone, Selection{URLs: req.URLs, Prefixes: req.Prefixes, Tags: req.Tags, All: req.All})
	switch {
	case errors.Is(err, ErrNoZone):
		adminapi.WriteError(w, http.StatusNotFound, err.Error())
	case err != nil:
		adminapi.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		adminapi.WriteJSON(w, http.StatusOK, map[string]int{"purged": n})
	}
}

// checkZones compares the cache zones the routes of cfg use with the zones
// kept at runtime, for GET /config/check.
func checkZones(cfg *config.Config, zones []ZoneStats) []module.DriftDifference {
	inUse := map[string]bool{}
	for _, r := range cfg.Routes {
		for _, m := range r.Middleware {
			if m.Module == "cache" {
				inUse[zoneOf(m)] = true
			}
		}
	}
	live := make(map[string]ZoneStats, len(zones))
	for _, z := range zones {
		live[z.Zone] = z
	}
	var diffs []module.DriftDifference
	for _, name := range slices.Sorted(maps.Keys(inUse)) {
		if _, ok := live[name]; ok {
			continue
		}
		diffs = append(diffs, module.DriftDifference{ID: "cache:zone:" + name + ":missing", Category: "cache", Kind: module.DriftKind, Name: name,
			Detail:  fmt.Sprintf("a route uses cache zone %s, but no zone of that name is running", name),
			Config:  name,
			Reapply: "apply the config again to open the zone"})
	}
	for _, z := range zones {
		if inUse[z.Zone] {
			continue
		}
		diffs = append(diffs, module.DriftDifference{ID: "cache:zone:" + z.Zone + ":kept", Category: "cache", Kind: module.InfoKind, Name: z.Zone,
			Detail:  fmt.Sprintf("cache zone %s is kept, though no route uses it now: a config applied before still holds it", z.Zone),
			Running: zoneState{Keys: z.Keys, Bytes: z.Bytes, DiskEntries: z.DiskEntries, DiskBytes: z.DiskBytes}})
	}
	return diffs
}

// zoneOf returns the zone a route's cache middleware uses: its zone param,
// or default.
func zoneOf(m config.ModuleRef) string {
	var name string
	if v := m.Params.Field("zone"); !v.IsZero() {
		if err := v.Decode(&name); err != nil {
			return DefaultZone
		}
	}
	if name == "" {
		return DefaultZone
	}
	return name
}

// zoneState is a cache zone as a check reports it.
type zoneState struct {
	Keys        int   `json:"keys"`
	Bytes       int64 `json:"bytes"`
	DiskEntries int   `json:"disk_entries"`
	DiskBytes   int64 `json:"disk_bytes"`
}
