package admin

import (
	"strings"
	"testing"

	"github.com/lesismal/fit/config"
)

// TestAnnotateListeners: a listener automatic HTTPS makes is marked so, with
// the TLS and ACME it serves; one the config writes is not automatic, even
// when it is named https.
func TestAnnotateListeners(t *testing.T) {
	gen, err := config.Load([]byte(`{
		"auto_https": {"https_port": 18443, "http_port": 18080},
		"routes": [{"match": {"host": ["a.example", "www.a.example"]}, "handler": {"module": "respond", "params": {"body": "ok"}}}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	ls := []listenerJSON{{Name: "https", Address: "[::]:18443"}, {Name: "http", Address: "[::]:18080"}}
	annotateListeners(ls, gen)
	if !ls[0].Auto || !ls[0].TLS || strings.Join(ls[0].ACME, ",") != "a.example,www.a.example" {
		t.Errorf("the generated https listener: %+v", ls[0])
	}
	if !ls[1].Auto || ls[1].TLS {
		t.Errorf("the generated http listener: %+v", ls[1])
	}

	written, err := config.Load([]byte(`{
		"listeners": [{"name": "https", "address": "127.0.0.1:0", "tls": {}}],
		"routes": [{"match": {"host": ["a.example"]}, "handler": {"module": "respond", "params": {"body": "ok"}}}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	ls = []listenerJSON{{Name: "https", Address: "127.0.0.1:1"}}
	annotateListeners(ls, written)
	if ls[0].Auto {
		t.Errorf("a listener the config writes is automatic: %+v", ls[0])
	}
	if !ls[0].TLS || strings.Join(ls[0].ACME, ",") != "a.example" {
		t.Errorf("the written https listener: %+v", ls[0])
	}

	plain, err := config.Load([]byte(`{"listeners": [{"name": "web", "address": "127.0.0.1:0"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	ls = []listenerJSON{{Name: "web", Address: "127.0.0.1:1"}}
	annotateListeners(ls, plain)
	if ls[0].Auto || ls[0].TLS || len(ls[0].ACME) != 0 {
		t.Errorf("a listener without tls: %+v", ls[0])
	}

	ls = []listenerJSON{{Name: "https", Address: "[::]:443"}}
	annotateListeners(ls, nil)
	if ls[0].Auto || ls[0].TLS {
		t.Errorf("without a config: %+v", ls[0])
	}
}
