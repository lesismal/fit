package cli_test

// The tests serve configs of every module and provider fit ships with, as
// fit's own main package has them. An external test package: app/standard
// imports packages that import cli (cluster/clustercli), and the blank
// imports link them into the same test binary as cli's own tests.
import (
	_ "github.com/lesismal/fit/app/standard"
	_ "github.com/lesismal/fit/modules/standard"
	_ "github.com/lesismal/fit/provider/standard"
)
