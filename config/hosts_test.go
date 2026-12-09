package config

import (
	"slices"
	"testing"
)

// TestHostsLoad: hosts are read as written, with their position in the
// config, and an unknown field in one is an error like any other.
func TestHostsLoad(t *testing.T) {
	c, err := Load([]byte(`{
  "listeners": [{"name": "web", "address": ":8080"}],
  "hosts": [
    {"name": "Example.com", "listeners": ["web"], "note": "the marketing site"},
    {"name": "*.a.example"}
  ]
}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Hosts) != 2 {
		t.Fatalf("hosts: %+v", c.Hosts)
	}
	h := c.Hosts[0]
	if h.Name != "Example.com" || !slices.Equal(h.Listeners, []string{"web"}) || h.Note != "the marketing site" {
		t.Errorf("host: %+v", h)
	}
	if got := h.At.Field("name").Path(); got != "hosts[0].name" {
		t.Errorf("name path = %q", got)
	}
	if line, _ := h.At.Pos(); line != 4 {
		t.Errorf("host line = %d, want 4", line)
	}
	if c.Hosts[1].Name != "*.a.example" || len(c.Hosts[1].Listeners) != 0 {
		t.Errorf("wildcard host: %+v", c.Hosts[1])
	}

	checkErrors(t, `{"hosts": [{"name": "a.example", "port": 80}]}`, []string{`1:34: hosts[0].port: unknown field`})
	checkErrors(t, `{"hosts": [{}]}`, []string{`1:12: hosts[0].name: missing required field`})
}

// TestHostsValidate: a host is a name, once, and it names existing
// listeners only.
func TestHostsValidate(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want []string
	}{
		{
			name: "a bad name",
			doc:  `{"listeners": [{"name": "web", "address": ":8080"}], "hosts": [{"name": "a..b"}]}`,
			want: []string{`1:73: hosts[0].name: "a..b" is not a valid host name`},
		},
		{
			name: "an empty name",
			doc:  `{"listeners": [{"name": "web", "address": ":8080"}], "hosts": [{"name": ""}]}`,
			want: []string{`1:73: hosts[0].name: the host is empty`},
		},
		{
			name: "a wildcard on an IP address",
			doc:  `{"listeners": [{"name": "web", "address": ":8080"}], "hosts": [{"name": "*.1.2.3.4"}]}`,
			want: []string{`1:73: hosts[0].name: "*.1.2.3.4" puts a wildcard on an IP address`},
		},
		{
			name: "a name written twice",
			doc:  `{"listeners": [{"name": "web", "address": ":8080"}], "hosts": [{"name": "a.example"}, {"name": "A.example"}]}`,
			want: []string{`1:96: hosts[1].name: another host is already named "A.example"`},
		},
		{
			name: "a listener that is not there",
			doc:  `{"listeners": [{"name": "web", "address": ":8080"}], "hosts": [{"name": "a.example", "listeners": ["api"]}]}`,
			want: []string{`1:100: hosts[0].listeners[0]: there is no listener named "api"`},
		},
		{
			name: "the listeners HTTPS by default makes",
			doc:  `{"hosts": [{"name": "a.example", "listeners": ["https"]}, {"name": "b.example", "listeners": ["http"]}]}`,
		},
		{
			name: "the http listener redirects are off",
			doc:  `{"auto_https": {"disable_redirects": true}, "hosts": [{"name": "a.example", "listeners": ["http"]}]}`,
			want: []string{`1:91: hosts[0].listeners[0]: there is no listener named "http"`},
		},
		{
			name: "HTTPS by default off",
			doc:  `{"auto_https": {"disable": true}, "hosts": [{"name": "a.example"}]}`,
			want: []string{`listeners: at least one listener is needed`},
		},
		{
			name: "a host name HTTPS by default cannot certify",
			doc:  `{"hosts": [{"name": "*.a.example"}]}`,
			want: []string{`listeners: at least one listener is needed, or a route or host whose name HTTPS by default can certify`},
		},
		{
			name: "the wildcard forms stay apart",
			doc:  `{"listeners": [{"name": "web", "address": ":8080"}], "hosts": [{"name": "*.a.example"}, {"name": "**.a.example"}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load([]byte(tt.doc))
			var got []string
			if err != nil {
				errs, ok := err.(Errors)
				if !ok {
					t.Fatalf("error is %T, not Errors", err)
				}
				for _, e := range errs {
					got = append(got, e.Error())
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("errors:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// TestAutoNamesHosts: hosts' names are certificates' too, by listener, in
// the order written, each once, routes' names first.
func TestAutoNamesHosts(t *testing.T) {
	c, err := Load([]byte(`{
  "listeners": [{"name": "web", "address": ":8080"}, {"name": "secure", "address": ":8443", "tls": {}}],
  "routes": [{"listeners": ["secure"], "match": {"host": ["A.example"]}, "handler": {"module": "respond"}}],
  "hosts": [
    {"name": "B.example", "listeners": ["secure"]},
    {"name": "C.example"},
    {"name": "a.example", "listeners": ["secure"]},
    {"name": "*.wild.example"},
    {"name": "localhost"}
  ]
}`))
	if err != nil {
		t.Fatal(err)
	}
	for listener, want := range map[string][]string{
		"secure": {"a.example", "b.example", "c.example"},
		"web":    {"c.example"},
		"":       {"a.example", "b.example", "c.example"},
	} {
		if got := c.autoNames(listener); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", listener, got, want)
		}
	}

	// Hosts alone make the https listener, with their names as its certificates.
	c, err = Load([]byte(`{"hosts": [{"name": "a.example"}, {"name": "b.example", "listeners": ["https"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	ls, redirect := c.Effective()
	if len(ls) != 2 || ls[0].Name != AutoHTTPSListener || ls[1].Name != AutoHTTPListener || redirect[AutoHTTPListener] != 443 {
		t.Fatalf("listeners: %+v, redirects %v", ls, redirect)
	}
	if got := ls[0].TLS.ACME; !slices.Equal(got, []string{"a.example", "b.example"}) {
		t.Errorf("https ACME: %v", got)
	}
}
