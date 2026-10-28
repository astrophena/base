// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package cli_test

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"go.astrophena.name/base/cli"
)

// Run can use an explicit environment in tests.
func ExampleRun() {
	app := cli.AppFunc(func(ctx context.Context) error {
		_, err := fmt.Fprintln(cli.GetEnv(ctx).Stdout, "Hello, world!")
		return err
	})
	ctx := cli.WithEnv(context.Background(), &cli.Env{
		Getenv: func(string) string { return "" },
		Stdin:  strings.NewReader(""),
		Stdout: os.Stdout,
		Stderr: io.Discard,
	})
	if err := cli.Run(ctx, app); err != nil {
		log.Fatal(err)
	}
	// Output: Hello, world!
}
