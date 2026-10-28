// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package tgmarkup_test

import (
	"fmt"

	"go.astrophena.name/base/tgmarkup"
)

func ExampleFromMarkdown() {
	msg := tgmarkup.FromMarkdown("😀 **Ready**")
	fmt.Printf("%q\n", msg.Text)
	for _, entity := range msg.Entities {
		fmt.Printf("%s: offset=%d length=%d\n", entity.Type, entity.Offset, entity.Length)
	}
	// Output:
	// "😀 Ready\n\n"
	// bold: offset=3 length=5
}

func ExampleEscape() {
	name := "user_name [admin]"
	fmt.Println("Hello, **" + tgmarkup.Escape(name) + "**!")
	// Output: Hello, **user\_name \[admin\]**!
}
