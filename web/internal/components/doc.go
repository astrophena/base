// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

//go:generate go tool templ fmt .
//go:generate go tool templ generate -include-version=false

// Package components renders HTML error and debug pages.
//
// Edit the .templ sources, then regenerate their Go files from the module root:
//
//	$ go generate ./web/internal/components
package components
