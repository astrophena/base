// © 2025 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package systemd

import (
	"context"
	"net"
)

// Socket retrieves a named listener from systemd socket activation.
// The caller must close it. LISTEN_PID must identify this process, LISTEN_FDS
// must describe the inherited descriptors, and name must match LISTEN_FDNAMES.
// Environment values are read through [go.astrophena.name/base/cli.GetEnv].
//
// Socket is implemented only on Linux; other platforms return an error.
func Socket(ctx context.Context, name string) (net.Listener, error) {
	return socket(ctx, name)
}
