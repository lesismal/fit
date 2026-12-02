package cli

import (
	"github.com/lesismal/fit/adapter"
	"github.com/lesismal/fit/cli/adminclient"
	"github.com/lesismal/fit/provider/file"
)

// configPaths is the -c flag (adminclient.ConfigPaths).
type configPaths = adminclient.ConfigPaths

const configFlagUsage = "a config file, or a directory of them, to %s; give -c again for more, which are merged (fit.json when none is given). " +
	"A file is fit's .conf format, YAML (.yaml, .yml) or JSON (comments and trailing commas allowed); " +
	"a directory's are those, in its subdirectories too; an nginx config or a Caddyfile is converted with fit adapt -from first"

// loadSet reads and adapts the config paths name, merged.
var loadSet = adminclient.LoadSet

func watchedFiles(srcs []adapter.Source) []file.File {
	files := make([]file.File, len(srcs))
	for i, s := range srcs {
		files[i] = file.File{Path: s.Path, Data: s.Data}
	}
	return files
}

func sources(files []file.File) []adapter.Source {
	srcs := make([]adapter.Source, len(files))
	for i, f := range files {
		srcs[i] = adapter.Source{Path: f.Path, Data: f.Data}
	}
	return srcs
}
