// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package cli_test

import (
	"context"
	"flag"
	"fmt"

	"go.astrophena.name/base/cli"
)

func ExampleMain() { cli.Main(new(app)) }

type app struct {
	name string
}

func (a *app) Flags(fs *flag.FlagSet) {
	fs.StringVar(&a.name, "name", "world", "Name to greet.")
}

func (a *app) Run(ctx context.Context) error {
	_, err := fmt.Fprintf(cli.GetEnv(ctx).Stdout, "Hello, %s!\n", a.name)
	return err
}
