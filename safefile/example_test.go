// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package safefile_test

import (
	"log"

	"go.astrophena.name/base/safefile"
)

func ExampleWriteFile() {
	data := []byte(`{"theme":"dark"}`)
	if err := safefile.WriteFile("config.json", data, 0o600); err != nil {
		log.Fatal(err)
	}
}
