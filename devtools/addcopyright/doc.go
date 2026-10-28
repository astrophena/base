// © 2025 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

/*
Addcopyright adds missing copyright headers to repository files.

Run from the repository root:

	$ go tool addcopyright
	$ go tool addcopyright -check
	$ go tool addcopyright -dry

Configure supported extensions in .devtools/config.txtar. For Go files, a
minimal configuration is:

	-- copyright/template.go --
	// Copyright %d Example Authors.

	-- copyright/header.go --
	// Copyright
	-- copyright/exclusions.json --
	["vendor/*", "generated.go"]

The template is prepended when a file does not start with its configured header.
%d is replaced with the file's modification year. Both a template and a header
prefix are required for an extension. Exclusions match glob patterns or path
suffixes.

The command processes tracked files and untracked files that are not ignored.
-check reports missing headers and fails if any are missing.
-dry prints the proposed headers without writing files.
*/
package main

import (
	_ "embed"

	"go.astrophena.name/base/cli"
)

//go:embed doc.go
var doc []byte

func init() { cli.SetDocComment(doc) }
