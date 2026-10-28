// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package logger_test

import (
	"context"
	"log/slog"

	"go.astrophena.name/base/cli"
	"go.astrophena.name/base/logger"
)

// cli.Main sets up the logger passed to run.
func Example() { cli.Main(cli.AppFunc(run)) }

func run(ctx context.Context) error {
	logger.Info(ctx, "job finished", slog.String("job", "backup"))
	return nil
}
