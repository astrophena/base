// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

// Package txtar reads and writes text archives containing named files.
//
// An archive contains an optional comment followed by file entries:
//
//	Greeting fixture.
//	-- hello.txt --
//	Hello!
//
// Each marker starts a file whose contents continue until the next marker.
// Use [Parse] and [Format] to read and write this format.
package txtar
