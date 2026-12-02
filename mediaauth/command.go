package mediaauth

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/lesismal/fit/cli/adminclient"
	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/module"
)

// fit media-token and fit validate's check of the policies, registered
// here so that fit's command line links the policies only with the role
// (docs/decisions/038).
func init() {
	module.RegisterCommand(module.Command{Name: "media-token",
		Help: "print a token a media_auth policy's secret signs, for whip, whep\nand the other media handlers and roles", Run: runMediaToken})
	module.RegisterConfigCheck(module.ConfigCheck{Name: ID, Check: checkPolicies})
}

// configFlagUsage is fit's -c flag's usage, as the command line's other
// commands have it.
const configFlagUsage = "a config file, or a directory of them, to %s; give -c again for more, which are merged (fit.json when none is given). " +
	"A file is fit's .conf format, YAML (.yaml, .yml) or JSON (comments and trailing commas allowed); " +
	"a directory's are those, in its subdirectories too; an nginx config or a Caddyfile is converted with fit adapt -from first"

// checkPolicies compiles every media_auth policy as the role does when the
// config is applied, reading its secret files: a policy only a streaming
// listener names is not provisioned by any module, so compiling the graph
// alone would not find a missing or short secret_file.
func checkPolicies(c *config.Config) error {
	var errs []error
	for i := range c.MediaAuth {
		if _, err := New(&c.MediaAuth[i]); err != nil {
			errs = append(errs, fmt.Errorf("media_auth %q: %w", c.MediaAuth[i].Name, err))
		}
	}
	return errors.Join(errs...)
}

// patternList is a flag given again for more patterns, each of which may
// list several, separated by commas.
type patternList []string

func (p *patternList) String() string { return strings.Join(*p, ",") }

func (p *patternList) Set(v string) error {
	for s := range strings.SplitSeq(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			*p = append(*p, s)
		}
	}
	return nil
}

// runMediaToken prints a token a media_auth policy's secret signs, for a
// publisher or player to send as a bearer token or the token query
// parameter, and when it expires, on standard error.
func runMediaToken(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("media-token", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var cfgPaths adminclient.ConfigPaths
	var publish, play patternList
	fs.Var(&cfgPaths, "c", fmt.Sprintf(configFlagUsage, "read the policy from"))
	policy := fs.String("policy", "", "the media_auth policy whose secret signs the token (required)")
	key := fs.String("key", "", "the key of the policy's keyring to sign with; the first when left out, and an error for a policy with a single secret")
	fs.Var(&publish, "publish", "a stream pattern the token may publish, as live/* or room1-*; give it again, or separate them with commas, for more")
	fs.Var(&play, "play", "a stream pattern the token may play, as -publish has them")
	ttl := fs.Duration("ttl", 0, "how long the token is good for; the policy's token_ttl when left out")
	subject := fs.String("subject", "media-token", "who the token is for, as logs name it")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	switch {
	case fs.NArg() > 0:
		fmt.Fprintf(stderr, "fit media-token: unexpected argument %q\n", fs.Arg(0))
		return 2
	case *policy == "":
		fmt.Fprintln(stderr, "fit media-token: -policy is required")
		return 2
	case len(publish) == 0 && len(play) == 0:
		fmt.Fprintln(stderr, "fit media-token: give -publish, -play or both: a token that may do nothing is no use")
		return 2
	case *ttl < 0:
		fmt.Fprintln(stderr, "fit media-token: -ttl is negative")
		return 2
	}
	paths := cfgPaths.OrDefault()
	name := strings.Join(paths, ", ")
	set, _, err := adminclient.LoadSet(paths)
	var c *config.Config
	if err == nil {
		c, err = config.Load(set.JSON)
		err = set.MapErrors(err)
	}
	if err != nil {
		adminclient.PrintConfigError(stderr, "fit media-token", name, err)
		return 1
	}
	cfg := c.MediaAuthPolicy(*policy)
	switch {
	case cfg == nil:
		fmt.Fprintf(stderr, "fit media-token: %s has no media_auth policy named %q\n", name, *policy)
		return 1
	case cfg.Secret == "" && cfg.SecretFile == "" && len(cfg.Keys) == 0:
		fmt.Fprintf(stderr, "fit media-token: media_auth %q has neither secret, secret_file nor keys: tokens it would sign could not be checked by a running fit, which signs with a key of its own without one\n", *policy)
		return 1
	}
	p, err := New(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "fit media-token: media_auth %q: %v\n", *policy, err)
		return 1
	}
	var tok string
	var expiry time.Time
	grant := Grant{Publish: publish, Play: play}
	if *key != "" {
		if len(p.Keys()) == 0 {
			fmt.Fprintf(stderr, "fit media-token: media_auth %q has no keyring, so no key %q\n", *policy, *key)
			return 1
		}
		tok, expiry, err = p.IssueKey(*key, *subject, grant, *ttl)
	} else {
		tok, expiry, err = p.Issue(*subject, grant, *ttl)
	}
	if err != nil {
		fmt.Fprintf(stderr, "fit media-token: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, tok)
	fmt.Fprintf(stderr, "fit media-token: good until %s\n", expiry.UTC().Format(time.RFC3339))
	return 0
}
