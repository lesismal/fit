package clustercli_test

// The tests serve configs of the modules fit ships with, and a console, as
// fit's own main package has them (app/standard imports this package, and
// is linked in from an external test package).
import (
	_ "github.com/lesismal/fit/app/standard"
	_ "github.com/lesismal/fit/modules/standard"
)
