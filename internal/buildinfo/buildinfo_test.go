package buildinfo

import (
	"runtime/debug"
	"testing"
)

// vcs are the settings of a build from a checkout: commit 988340a03df1 at
// 10:58:01 UTC.
var vcs = []debug.BuildSetting{
	{Key: "vcs", Value: "git"},
	{Key: "vcs.revision", Value: "988340a03df12504221d64cf286b2506ae5b1e05"},
	{Key: "vcs.time", Value: "2026-12-09T10:58:01Z"},
	{Key: "vcs.modified", Value: "true"},
}

const (
	develPseudo = "v0.0.0-20261209105801-988340a03df1"
	fibPseudo   = "v1.12.2-0.20261205204451-b822b07b766f"
)

func TestFormatVersion(t *testing.T) {
	tests := []struct {
		name, version string
		settings      []debug.BuildSetting
		want          string
	}{
		{"release", "v1.2.3", nil, "v1.2.3"},
		{"release incompatible", "v2.0.0+incompatible", nil, "v2.0.0+incompatible"},
		{"release pre-release", "v1.0.0-rc.1", nil, "v1.0.0-rc.1"},
		{"release dirty", "v1.2.3+dirty", nil, "v1.2.3"},
		{"pseudo-version", fibPseudo, nil, fibPseudo},
		{"ldflags override", "v9.9.9", vcs, "v9.9.9"},
		{"devel with vcs settings", "(devel)", vcs, develPseudo},
		{"empty with vcs settings", "", vcs, develPseudo},
		{"devel without vcs settings", "(devel)", nil, "unknown"},
		{"empty", "", nil, "unknown"},
		{"unknown", "unknown", nil, "unknown"},
		{"devel with a short revision", "(devel)", []debug.BuildSetting{
			{Key: "vcs.revision", Value: "988340a"},
			{Key: "vcs.time", Value: "2026-12-09T10:58:01Z"},
		}, "unknown"},
		{"devel with no vcs.time", "(devel)", []debug.BuildSetting{
			{Key: "vcs.revision", Value: "988340a03df12504221d64cf286b2506ae5b1e05"},
		}, "unknown"},
	}
	for _, tt := range tests {
		if got := FormatVersion(tt.version, tt.settings); got != tt.want {
			t.Errorf("%s: FormatVersion(%q) = %q, want %q", tt.name, tt.version, got, tt.want)
		}
	}
}

func TestDepVersion(t *testing.T) {
	tests := []struct {
		name string
		dep  *debug.Module
		want string
	}{
		{"release", &debug.Module{Path: fibModule, Version: "v1.7.2"}, "v1.7.2"},
		{"pseudo-version", &debug.Module{Path: fibModule, Version: fibPseudo}, fibPseudo},
		{"dirty", &debug.Module{Path: fibModule, Version: "v1.7.2+dirty"}, "v1.7.2"},
		{"replace with a version", &debug.Module{Path: fibModule, Version: "v1.7.2",
			Replace: &debug.Module{Path: "example.com/fib", Version: "v1.8.0"}}, "v1.8.0"},
		{"replace with a local path", &debug.Module{Path: fibModule, Version: fibPseudo,
			Replace: &debug.Module{Path: "../fib"}}, fibPseudo},
		{"replace with a local path, no required version", &debug.Module{Path: fibModule,
			Replace: &debug.Module{Path: "../fib"}}, "unknown"},
		{"no version", &debug.Module{Path: fibModule, Version: "(devel)"}, "unknown"},
		{"no module", nil, "unknown"},
	}
	for _, tt := range tests {
		if got := DepVersion(tt.dep); got != tt.want {
			t.Errorf("%s: DepVersion = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestVersions(t *testing.T) {
	if fit, fib := Versions("v9.9.9"); fit != "v9.9.9" || fib == "" {
		t.Errorf("Versions: %q %q", fit, fib)
	}
	if fit, fib := versionsOf("", nil, false); fit != "unknown" || fib != "unknown" {
		t.Errorf("no build info: %q %q", fit, fib)
	}
	if fit, _ := versionsOf("v1", nil, false); fit != "v1" {
		t.Errorf("no build info, a version set: %q", fit)
	}
	// A release fit, and the fib go.mod requires.
	info := &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}, Deps: []*debug.Module{
		{Path: "example.com/other", Version: "v0.1.0"},
		{Path: fibModule, Version: "v1.7.2"},
	}}
	if fit, fib := versionsOf("", info, true); fit != "v1.2.3" || fib != "v1.7.2" {
		t.Errorf("recorded: %q %q", fit, fib)
	}
	// A build from a checkout: Go leaves fit's version "(devel)", and the
	// pseudo-version comes from the VCS settings.
	info.Main.Version = "(devel)"
	info.Settings = vcs
	if fit, _ := versionsOf("", info, true); fit != develPseudo {
		t.Errorf("devel: %q, want %q", fit, develPseudo)
	}
	// A dependency replaced by a version is that version; one replaced by a
	// local path falls back to the version go.sum holds.
	info.Deps[1].Replace = &debug.Module{Path: "example.com/fib", Version: "v0.0.1"}
	if _, fib := versionsOf("", info, true); fib != "v0.0.1" {
		t.Errorf("replaced by a version: %q", fib)
	}
	info.Deps[1].Replace = &debug.Module{Path: "../fib"}
	if _, fib := versionsOf("", info, true); fib != "v1.7.2" {
		t.Errorf("replaced by a local path: %q", fib)
	}
}
