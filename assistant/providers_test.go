package assistant

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/lesismal/fit/config"
)

// fakeEffective answers GET /config/effective with a base config and two
// providers, one of whose routes the base config shadowed.
func fakeEffective(sources int) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /config/effective", func(w http.ResponseWriter, _ *http.Request) {
		list := []string{`{"path": "/listeners/0", "source": "file"}`, `{"path": "/routes/0", "source": "docker", "from": "/routes/0"}`}
		for i := 2; i < sources; i++ {
			list = append(list, fmt.Sprintf(`{"path": "/routes/%d", "source": "etcd", "from": "/routes/%d"}`, i, i))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"version": 4, "etag": "\"x\"", "precedence": ["file", "docker", "kv"],
"config": {"listeners": [{"name": "web", "address": ":80"}]},
"sources": [`+strings.Join(list, ", ")+`],
"shadowed": [{"source": "docker", "from": "/routes/1", "name": "api", "by": "file"}]}`)
	})
	return mux
}

// TestConfigSources: the providers tool reads where the effective config
// came from, the precedence, and what a provider provided that the config
// shadowed, bounded and with a note when nothing is merged.
func TestConfigSources(t *testing.T) {
	a := toolsAssistant(t, &config.Config{}, func(o *Options) { o.API = fakeEffective(3) })
	out := mustRun(t, a, "config_sources", `{}`)
	var got struct {
		Version    uint64            `json:"version"`
		Precedence []string          `json:"precedence"`
		Sources    []providerSource  `json:"sources"`
		Total      int               `json:"total"`
		Shadowed   []shadowedElement `json:"shadowed"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != 4 || !slices.Equal(got.Precedence, []string{"file", "docker", "kv"}) || got.Total != 3 ||
		len(got.Sources) != 3 || got.Sources[1].Source != "docker" || got.Sources[1].From != "/routes/0" ||
		len(got.Shadowed) != 1 || got.Shadowed[0].Name != "api" || got.Shadowed[0].By != "file" {
		t.Errorf("%+v", got)
	}
	if tl := a.registry.Tool("config_sources"); tl == nil || tl.Group != GroupConfig || tl.Level != config.AssistantRead ||
		!slices.Contains(memberTools, "config_sources") {
		t.Errorf("%+v", tl)
	}
	// Many paths: the first are shown, and how many are not.
	a = toolsAssistant(t, &config.Config{}, func(o *Options) { o.API = fakeEffective(maxSources + 10) })
	out = mustRun(t, a, "config_sources", `{}`)
	if !strings.Contains(out, `"more":"10 more paths are not shown"`) || !strings.Contains(out, `"total":410`) {
		t.Errorf("%s", out)
	}
	// No provider: a note says every part is the base's.
	a = toolsAssistant(t, &config.Config{}, func(o *Options) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /config/effective", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"version": 1, "precedence": ["file"], "config": {}, "sources": []}`)
		})
		o.API = mux
	})
	if out := mustRun(t, a, "config_sources", `{}`); !strings.Contains(out, "no provider is configured") || !strings.Contains(out, `"sources":[]`) {
		t.Errorf("%s", out)
	}
}
