// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

// Package rr records and replays HTTP exchanges for tests.
//
// Open replays an existing trace by default. To record traces whose filenames
// match a regular expression, run:
//
//	$ go test -httprecord='testdata/.*[.]httprr'
//
// Recording sends requests through the transport passed to Open and replaces
// matching trace files.
package rr
