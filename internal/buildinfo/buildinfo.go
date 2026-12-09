// Package buildinfo reads the versions of fit and of the fib linked into it,
// as the build recorded them, for fit version and the Admin API's /node.
package buildinfo

import (
	"runtime/debug"
	"strings"
	"time"
)

const fibModule = "github.com/lesismal/fib"

// Versions returns fit's version, fit when it is not empty and else the
// module version Go recorded in the binary, and fib's; "unknown" for what the
// build did not record. A version reads as go.mod, go.sum and `go version -m`
// write it: a release tag (vX.Y.Z, +incompatible or another suffix) as it is,
// and a build from a checkout, which Go leaves "(devel)", as its
// pseudo-version v0.0.0-<yyyymmddhhmmss>-<12 hex of the commit>.
func Versions(fit string) (fitVersion, fibVersion string) {
	info, ok := debug.ReadBuildInfo()
	return versionsOf(fit, info, ok)
}

func versionsOf(fit string, info *debug.BuildInfo, ok bool) (string, string) {
	if !ok {
		if fit == "" {
			return "unknown", "unknown"
		}
		return FormatVersion(fit, nil), "unknown"
	}
	var settings []debug.BuildSetting
	if info != nil {
		settings = info.Settings
	}
	fib := "unknown"
	if info != nil {
		for _, dep := range info.Deps {
			if dep.Path == fibModule {
				fib = DepVersion(dep)
				break
			}
		}
		if fit == "" {
			fit = info.Main.Version
		}
	}
	return FormatVersion(fit, settings), fib
}

// FormatVersion says a module version as go.mod, go.sum and `go version -m`
// write it. A release tag (vX.Y.Z, vX.Y.Z+incompatible, or any other version
// Go recorded) is shown as it is, without its +dirty marker; a version Go
// left empty or as "(devel)", a build from a checkout, is shown as the
// pseudo-version v0.0.0-<yyyymmddhhmmss>-<12 hex of the commit>, made from the
// build's vcs.time and vcs.revision settings, "unknown" when the build
// recorded neither.
func FormatVersion(version string, settings []debug.BuildSetting) string {
	v := strings.TrimSuffix(strings.TrimSpace(version), "+dirty")
	if v != "" && v != "(devel)" && v != "unknown" {
		return v
	}
	if v == "unknown" {
		return v
	}
	var rev, when string
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.time":
			when = s.Value
		}
	}
	if len(rev) < 12 {
		return "unknown"
	}
	at, err := time.Parse(time.RFC3339, when)
	if err != nil {
		return "unknown"
	}
	return "v0.0.0-" + at.UTC().Format("20060102150405") + "-" + rev[:12]
}

// DepVersion says a dependency's version as go.mod writes it: the version a
// replace names, or, when it is replaced by a local path (which has no version
// of its own), the required version, the one go.sum holds. "unknown" when the
// build recorded none.
func DepVersion(dep *debug.Module) string {
	if dep == nil {
		return "unknown"
	}
	v := strings.TrimSuffix(strings.TrimSpace(dep.Version), "+dirty")
	if dep.Replace != nil {
		if rv := strings.TrimSuffix(strings.TrimSpace(dep.Replace.Version), "+dirty"); rv != "" && rv != "(devel)" {
			v = rv
		}
	}
	if v == "" || v == "(devel)" || v == "unknown" {
		return "unknown"
	}
	return v
}
