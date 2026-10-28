// © 2025 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package systemd

// State is an sd_notify assignment, such as "READY=1".
//
// See https://www.freedesktop.org/software/systemd/man/latest/sd_notify.html#Well-known%20assignments
// for the full list of assignments.
type State string

const (
	// Ready tells the service manager that service startup is
	// finished, or the service finished loading its configuration.
	//
	// See https://www.freedesktop.org/software/systemd/man/sd_notify.html#READY=1.
	Ready State = "READY=1"

	// Stopping tells the service manager that service is stopping.
	//
	// See https://www.freedesktop.org/software/systemd/man/sd_notify.html#STOPPING=1.
	Stopping State = "STOPPING=1"

	// Reloading tells the service manager that service is reloading.
	//
	// See https://www.freedesktop.org/software/systemd/man/sd_notify.html#RELOADING=1.
	Reloading State = "RELOADING=1"

	// watchdog tells the service manager to update the watchdog timestamp.
	//
	// See https://www.freedesktop.org/software/systemd/man/sd_notify.html#WATCHDOG=1.
	watchdog State = "WATCHDOG=1"
)

// Status returns a STATUS= notification with the given text.
//
//	systemd.Notify(ctx, systemd.Status("Loading configuration"))
func Status(status string) State {
	return State("STATUS=" + status)
}
