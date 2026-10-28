// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package version_test

import (
	"fmt"

	"go.astrophena.name/base/version"
)

func ExampleVersion() {
	fmt.Print(version.Version())
}

func ExampleUserAgent() {
	fmt.Println(version.UserAgent())
}
