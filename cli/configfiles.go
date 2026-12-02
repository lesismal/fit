package cli

import (
	"github.com/lesismal/fit/adapter"
	"github.com/lesismal/fit/cli/adminclient"
	"github.com/lesismal/fit/provider/file"
)

// configPaths is the -c flag (adminclient.ConfigPaths).
type configPaths = adminclient.ConfigPaths

const configFlagUsage = adminclient.ConfigFlagUsage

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
