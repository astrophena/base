// © 2025 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

//go:build linux

package systemd

import (
	"context"
	"log/slog"
	"net"
	"strconv"
	"sync/atomic"
	"time"

	"go.astrophena.name/base/cli"
	"go.astrophena.name/base/logger"
)

// Notify sends state to the sd_notify socket named by NOTIFY_SOCKET, read
// through [cli.GetEnv]. It does nothing when the variable is unset. Delivery
// errors are logged through ctx's logger rather than returned.
//
// See https://www.freedesktop.org/software/systemd/man/sd_notify.html.
func Notify(ctx context.Context, state State) {
	addr := &net.UnixAddr{
		Net:  "unixgram",
		Name: cli.GetEnv(ctx).Getenv("NOTIFY_SOCKET"),
	}

	if addr.Name == "" {
		// We're not running under systemd (NOTIFY_SOCKET is not set).
		return
	}

	conn, err := net.DialUnix(addr.Net, nil, addr)
	if err != nil {
		logger.Error(ctx, "sdnotify failed", slog.String("state", string(state)), slog.Any("err", err))
	}
	defer conn.Close()

	if _, err = conn.Write([]byte(state)); err != nil {
		logger.Error(ctx, "sdnotify failed", slog.String("state", string(state)), slog.Any("err", err))
	}
}

var watchdogStarted atomic.Bool

// Watchdog sends notifications every WATCHDOG_USEC/2 in a goroutine.
// It reads WATCHDOG_USEC through [cli.GetEnv] and stops when ctx is canceled.
// Call it once during startup. A missing, invalid, or nonpositive interval
// disables the watchdog; later calls have no effect.
func Watchdog(ctx context.Context) {
	// Don't start the watchdog if it's already started.
	if watchdogStarted.Load() {
		return
	}
	watchdogStarted.Store(true)

	interval := watchdogInterval(ctx)
	if interval > 0 {
		go func() {
			// Use the halved interval so we definitely don't miss the watchdog timeout.
			ticker := time.NewTicker(interval / 2)
			defer ticker.Stop()

			for {
				select {
				case <-ticker.C:
					Notify(ctx, watchdog)
				case <-ctx.Done():
					return
				}
			}
		}()
	}
}

func watchdogInterval(ctx context.Context) time.Duration {
	s, err := strconv.Atoi(cli.GetEnv(ctx).Getenv("WATCHDOG_USEC"))
	if err != nil {
		return 0
	}
	if s <= 0 {
		return 0
	}
	return time.Duration(s) * time.Microsecond
}
