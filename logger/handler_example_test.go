// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package logger_test

import (
	"context"
	"log/slog"
	"os"

	"go.astrophena.name/base/logger"
)

func ExampleNew() {
	log := logger.New(nil)
	log.Attach(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: log.Level,
	}))

	ctx := logger.Put(context.Background(), log)
	logger.Info(ctx, "job finished", slog.String("job", "backup"))
}
