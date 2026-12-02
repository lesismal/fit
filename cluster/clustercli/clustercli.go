// Package clustercli adds the manager of other fits to fit's command line:
// fit cluster, and to fit run the manager (admin.cluster) and the link of a
// member to one (admin.cluster_member). A fit that imports it, as
// app/standard does, has them; one without it carries none of package
// cluster's code and refuses a config that sets either.
package clustercli

import (
	"fmt"
	"os"

	"github.com/lesismal/fit/admin"
	appconsole "github.com/lesismal/fit/app/console"
	"github.com/lesismal/fit/cli"
	"github.com/lesismal/fit/cluster"
	"github.com/lesismal/fit/internal/buildinfo"
)

func init() {
	cli.RegisterRunHook(cli.RunHook{Name: "cluster", Start: start})
}

// start starts the manager env's config asks for, admin.cluster, served in
// the console as the module cluster, and the link to a manager,
// admin.cluster_member, once the console runs.
func start(env cli.RunEnv) (*cli.RunParts, error) {
	c := env.Config
	var manager *cluster.Manager
	var link *cluster.MemberLink
	parts := &cli.RunParts{Close: func() {
		// The link to a manager serves the Admin API too; the manager's
		// calls go out on the listeners' engine: both closed before it is.
		if link != nil {
			link.Close()
		}
		if manager != nil {
			manager.Close()
		}
	}}
	// The config checked that a manager has a console, and fit run that it
	// has a store.
	if c.Admin.Cluster != nil && c.Admin.Console != nil && env.Store != nil {
		// The settings, the store and the engine are there: New fails only
		// for link_address, which it listens on.
		var err error
		manager, err = cluster.New(cluster.Options{Engine: env.Engine, Settings: c.Admin.Cluster, Store: env.Store, Logf: env.Logf, NodeID: env.NodeID})
		if err != nil {
			return nil, err
		}
		if env.Admin != nil {
			// fit cluster reaches the manager through its Admin API (I150).
			env.Admin.SetCluster(manager.AdminAPI())
		}
		fmt.Fprintf(env.Stdout, "fit: managing %d members (admin.cluster)\n", len(manager.Members()))
		if info := manager.LinkInfo(""); info.Enabled {
			fmt.Fprintf(env.Stdout, "fit: members link to %s (certificate %s)\n", info.Address, info.Fingerprint)
		}
		parts.Modules = func() []*appconsole.Module { return []*appconsole.Module{manager.Module()} }
		// A manager's users do what their roles let them (I148): the
		// console asks it about each request, and the assistant never does
		// more for a user than the user may.
		parts.Console = &admin.ConsoleExtras{Gate: manager.ConsoleGate, AssistantCap: manager.AssistantCap, Cluster: manager.Assistant()}
		parts.ConsoleStarted = func(console *admin.Console) { manager.SetConsole(console.Users, console.AssistantLevel) }
	}
	// A member of a manager's that links out to it, admin.cluster_member:
	// the manager reaches the Admin API, in process, over the link.
	if m := c.Admin.ClusterMember; m != nil {
		parts.AfterConsole = func() error {
			keep := cluster.MemoryKeeper()
			switch {
			case env.Store != nil:
				keep = cluster.StoreKeeper(env.Store)
			case env.BesidePrefix != "":
				keep = cluster.FileKeeper(env.BesidePrefix + cluster.MemberFileSuffix)
			default:
				env.Warnf("fit: the credential admin.cluster_member enrolls for is kept nowhere, with no store and a config on standard input: it lasts until fit stops\n")
			}
			host, _ := os.Hostname()
			fitVersion, _ := buildinfo.Versions(cli.Version)
			var err error
			link, err = cluster.StartMember(cluster.MemberOptions{Engine: env.Engine, Settings: m,
				API:             admin.LinkAPI(c.Admin, env.Configs, env.Applied, env.Logf),
				MaxRequestBytes: c.Admin.ConfigBytes() + 64<<10, Keeper: keep,
				Node: cluster.MemberNode{ID: env.NodeID, Hostname: host, FitVersion: fitVersion}, Logf: env.Logf})
			if err != nil {
				return err
			}
			fmt.Fprintf(env.Stdout, "fit: linking to the manager at %s (admin.cluster_member)\n", m.Manager)
			return nil
		}
	}
	if manager == nil && parts.AfterConsole == nil {
		return nil, nil
	}
	return parts, nil
}
