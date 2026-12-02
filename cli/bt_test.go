package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// TestBTRegistered: fit bt is package bittorrent's command
// (module.RegisterCommand), which fit help lists and fit runs.
func TestBTRegistered(t *testing.T) {
	var out bytes.Buffer
	if run([]string{"help"}, &out, io.Discard); !strings.Contains(out.String(), "bt         a running fit's BitTorrent client") {
		t.Fatal("fit help does not list bt")
	}
	out.Reset()
	if code := run([]string{"bt", "help"}, &out, io.Discard); code != 0 || !strings.Contains(out.String(), "fit bt add") {
		t.Fatalf("fit bt help: %d %s", code, out.String())
	}
}
