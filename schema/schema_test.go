package schema

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"testing"

	_ "github.com/lesismal/fit/modules/standard"
)

var update = flag.Bool("update", false, "rewrite fit.schema.json")

const file = "fit.schema.json"

// TestSchemaUpToDate fails when a config type, a struct tag or a standard
// module changed without fit.schema.json being regenerated.
func TestSchemaUpToDate(t *testing.T) {
	got, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(file, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date; run: go test ./schema -update", file)
	}
}

func TestSchemaShape(t *testing.T) {
	out, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Required []string `json:"required"`
		Defs     map[string]struct {
			Required   []string                   `json:"required"`
			Properties map[string]json.RawMessage `json:"properties"`
			AllOf      []json.RawMessage          `json:"allOf"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}
	// listeners may be left out, for HTTPS by default to make them.
	if len(s.Required) != 0 {
		t.Fatalf("root required = %v", s.Required)
	}
	listener := s.Defs["config.Listener"]
	if _, ok := listener.Properties["At"]; ok || len(listener.Properties) != 9 {
		t.Fatalf("listener properties = %v", listener.Properties)
	}
	if string(listener.Properties["protocols"]) == "" {
		t.Fatal("listener has no protocols")
	}
	handlers := s.Defs["http.handlers"]
	if len(handlers.AllOf) == 0 || string(handlers.Properties["module"]) == "" {
		t.Fatalf("http.handlers = %+v", handlers)
	}
	if _, ok := s.Defs["http.handlers.respond"]; !ok {
		t.Fatal("respond's params are not defined")
	}
	if _, ok := s.Defs["http.middleware"]; !ok {
		t.Fatal("the middleware ref is not defined")
	}
}

// TestCommonFields: an object of many fields marks the few most configs set
// (fit:"common"), so that the console shows them and folds the rest under
// More settings; it never marks them all, which would fold nothing.
func TestCommonFields(t *testing.T) {
	out, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Defs map[string]struct {
			Required   []string                  `json:"required"`
			Properties map[string]map[string]any `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}
	const many = 9
	for name, d := range s.Defs {
		common := 0
		for _, p := range d.Properties {
			if p[CommonKeyword] == true {
				common++
			}
		}
		if len(d.Properties) >= many && common+len(d.Required) == 0 {
			t.Errorf("%s has %d fields and none common or required: tag the few most configs set fit:\"common\"", name, len(d.Properties))
		}
		if common > 0 && common == len(d.Properties) {
			t.Errorf("%s marks every field common", name)
		}
	}
}

// TestAssistantWriteSchema: the assistant's users' level and its
// default_level offer write, above apply; confirm_writes, which turned
// confirmation off, is no longer a field: every write waits for the person.
func TestAssistantWriteSchema(t *testing.T) {
	out, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Defs map[string]struct {
			Properties map[string]struct {
				Enum    []string        `json:"enum"`
				Type    string          `json:"type"`
				Default json.RawMessage `json:"default"`
			} `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}
	levels := func(def, prop string) []string {
		t.Helper()
		got := s.Defs[def].Properties[prop].Enum
		if len(got) == 0 || got[len(got)-1] != "write" {
			t.Errorf("%s.%s: %v", def, prop, got)
		}
		return got
	}
	levels("config.Assistant", "default_level")
	levels("config.AssistantUser", "level")
	if cw, ok := s.Defs["config.AssistantUser"].Properties["confirm_writes"]; ok {
		t.Errorf("confirm_writes is still in the schema: %+v", cw)
	}
}
