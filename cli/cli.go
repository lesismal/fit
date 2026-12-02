// Package cli is fit's command line: run, validate, build and the rest.
// Command fit is a main package that calls Main with the modules and
// providers fit ships with imported; one fit build generates is the same,
// with modules of its own besides, and Main serves both.
package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/lesismal/fit/module"
)

const usage = `fit is a reverse proxy, static file server and API gateway built on fib.

Usage:

	fit <command> [arguments]

Commands:

	run        serve a config, from files or directories, until SIGINT or SIGTERM
	validate   check a config without running it
	check      ask a running fit, through its Admin API, whether what it runs
	           agrees with the config it runs from, and list the differences
	adapt      convert a config between .conf, YAML and native JSON, or from
	           nginx or a Caddyfile into one of them
	schema     print the JSON Schema of the native config
	build      build a fit with more modules, or fewer, as fit build -h says
	version    print the versions of fit, fib and Go
	hash-password
	           print the bcrypt hash of a password, asked for twice, masked, on
	           a terminal, or read from standard input, for basic_auth and the
	           console's users
	media-token
	           print a token a media_auth policy's secret signs, for whip, whep
	           and the other media handlers and roles
	token      issue, list, change and revoke the link tokens a running fit's
	           tunnel hub and LLM listeners take, through its Admin API
	sync       run one pipeline of the config's sync on its own, as a job
	           with --once, without serving anything else (fit sync run
	           [-c config]... [--once] <pipeline>); and a running fit's
	           pipelines, through its Admin API: status, pause, resume,
	           snapshot, checkpoint, test and dry-run
	bt         a running fit's BitTorrent client, through its Admin API: list,
	           add, inspect, pause, resume and remove torrents, set their
	           limits and switch the alternative rates
	store     export or import the config kept encrypted in admin.store
	cluster    a manager's members, groups, diffs, metrics, certificates and
	           logs, and its rollouts started, followed and aborted, through
	           its Admin API
	help       print this help
`

// Main runs the command args names, args without the program's name, and
// returns the process's exit code: 0 on success, 1 when the command failed,
// 2 when it was used wrongly.
func Main(args []string, stdout, stderr io.Writer) int {
	return run(args, stdout, stderr)
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText())
		return 2
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "-help" || args[0] == "--help" {
		fmt.Fprint(stdout, usageText())
		return 0
	}
	if c, ok := moduleCommand(args[0]); ok {
		return c.Run(args[1:], stdout, stderr)
	}
	switch args[0] {
	case "run":
		return runRun(args[1:], stdout, stderr)
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "adapt":
		return runAdapt(args[1:], stdout, stderr)
	case "schema":
		return runSchema(args[1:], stdout, stderr)
	case "build":
		return runBuild(args[1:], stdout, stderr)
	case "version":
		return runVersion(args[1:], stdout, stderr)
	case "hash-password":
		return runHashPassword(args[1:], stdout, stderr)
	case "media-token":
		return runMediaToken(args[1:], stdout, stderr)
	case "token":
		return runToken(args[1:], stdout, stderr)
	case "store":
		return runStore(args[1:], stdout, stderr)
	case "sync":
		return runSync(args[1:], stdout, stderr)
	case "cluster":
		return runCluster(args[1:], stdout, stderr)
	case "bt":
		return runBT(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "fit: unknown command %q\n\n%s", args[0], usageText())
		return 2
	}
}

// moduleCommand is the command module packages added under name
// (module.RegisterCommand).
func moduleCommand(name string) (module.Command, bool) {
	for _, c := range module.Commands() {
		if c.Name == name {
			return c, true
		}
	}
	return module.Command{}, false
}

// usageText is fit's help: its own commands and those module packages
// added, in the order of their names, before help.
func usageText() string {
	const helpLine = "\thelp       print this help\n"
	var b strings.Builder
	for _, c := range module.Commands() {
		lines := strings.Split(strings.TrimRight(c.Help, "\n"), "\n")
		if len(c.Name) <= 9 {
			fmt.Fprintf(&b, "\t%-10s %s\n", c.Name, lines[0])
		} else {
			fmt.Fprintf(&b, "\t%s\n\t           %s\n", c.Name, lines[0])
		}
		for _, l := range lines[1:] {
			fmt.Fprintf(&b, "\t           %s\n", l)
		}
	}
	return strings.Replace(usage, helpLine, b.String()+helpLine, 1)
}
