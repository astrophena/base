// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package systemd_test

import (
	"context"

	"go.astrophena.name/base/cli"
	"go.astrophena.name/base/systemd"
)

func ExampleWatchdog() { cli.Main(cli.AppFunc(run)) }

func run(ctx context.Context) error {
	systemd.Notify(ctx, systemd.Ready)
	systemd.Watchdog(ctx)
	defer systemd.Notify(ctx, systemd.Stopping)

	<-ctx.Done()
	return nil
}
