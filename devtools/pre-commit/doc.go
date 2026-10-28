// © 2025 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

/*
Pre-commit runs repository checks.

Run it from the repository root:

	$ go tool pre-commit

Configure an ordered array of checks in .devtools/config.txtar:

	-- pre-commit.json --
	[
	  {"run": ["go", "test", "./..."]},
	  {"run": ["go", "vet", "./..."], "only_in_ci": true}
	]

Each run array contains a program and its arguments, executed without a shell.
Checks run in order and stop at the first failure. Failures include the command's
stdout and stderr; successful output is suppressed.

Set skip_in_ci or only_in_ci to select checks when CI=true. Outside CI, the
command installs .git/hooks/pre-commit if it is absent, before running checks.
An existing hook is left in place. In CI, no hook is installed.
*/
package main

import (
	_ "embed"

	"go.astrophena.name/base/cli"
)

//go:embed doc.go
var doc []byte

func init() { cli.SetDocComment(doc) }
