package module

import (
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/lesismal/fit/config"
)

// Command is a subcommand of fit a module's package adds, as fit bt or fit
// sync: fit's command line lists it in its help and runs it, and imports
// none of the packages that add them, so that a build with fewer modules
// has fewer commands and none of their code.
type Command struct {
	// Name is what follows fit on the command line, as "bt".
	Name string
	// Help is its entry in fit's help: what it does, in lines of at most
	// 64 characters, the first one short; the help indents the lines that
	// follow.
	Help string
	// Run runs it with the arguments after its name, and returns the
	// process's exit code: 0 on success, 1 when it failed, 2 when it was
	// used wrongly.
	Run func(args []string, stdout, stderr io.Writer) int
}

var (
	commandMu sync.Mutex
	commands  []Command
)

// RegisterCommand adds a subcommand. It is called from the package's init;
// a name registered twice, or one without Run, panics.
func RegisterCommand(c Command) {
	commandMu.Lock()
	defer commandMu.Unlock()
	if c.Name == "" || c.Run == nil || slices.ContainsFunc(commands, func(o Command) bool { return o.Name == c.Name }) {
		panic("module: RegisterCommand: no name or Run, or " + c.Name + " registered twice")
	}
	commands = append(commands, c)
}

// Commands returns the subcommands the packages registered, by name.
func Commands() []Command {
	commandMu.Lock()
	defer commandMu.Unlock()
	out := slices.Clone(commands)
	slices.SortFunc(out, func(a, b Command) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// ConfigCheck is a check of a config a module's package adds to fit
// validate, for what compiling the config does not find: a file a part of
// the config reads only when it runs, as a media_auth policy's secret.
type ConfigCheck struct {
	// Name says what it checks, as "media_auth".
	Name string
	// Check returns what is wrong with c, nil when nothing is.
	Check func(c *config.Config) error
}

var (
	checkMu sync.Mutex
	checks  []ConfigCheck
)

// RegisterConfigCheck adds a check to fit validate. It is called from the
// package's init; a name registered twice panics.
func RegisterConfigCheck(c ConfigCheck) {
	checkMu.Lock()
	defer checkMu.Unlock()
	if c.Name == "" || c.Check == nil || slices.ContainsFunc(checks, func(o ConfigCheck) bool { return o.Name == c.Name }) {
		panic("module: RegisterConfigCheck: no name or Check, or " + c.Name + " registered twice")
	}
	checks = append(checks, c)
}

// ConfigChecks returns the checks the packages registered, by name.
func ConfigChecks() []ConfigCheck {
	checkMu.Lock()
	defer checkMu.Unlock()
	out := slices.Clone(checks)
	slices.SortFunc(out, func(a, b ConfigCheck) int { return strings.Compare(a.Name, b.Name) })
	return out
}
