// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package txtar_test

import (
	"fmt"
	"log"

	"go.astrophena.name/base/txtar"
)

func ExampleParse() {
	ar := txtar.Parse([]byte(`Greeting fixture.
-- hello.txt --
Hello!
`))
	for _, file := range ar.Files {
		fmt.Printf("%s: %s", file.Name, file.Data)
	}
	// Output: hello.txt: Hello!
}

func ExampleFormat() {
	ar := &txtar.Archive{
		Comment: []byte("Greeting fixture."),
		Files: []txtar.File{
			{
				Name: "hello.txt",
				Data: []byte("Hello!"),
			},
		},
	}
	fmt.Print(string(txtar.Format(ar)))
	// Output:
	// Greeting fixture.
	// -- hello.txt --
	// Hello!
}

func ExampleExtract() {
	ar, err := txtar.ParseFile("input.txtar")
	if err != nil {
		log.Fatal(err)
	}
	if err := txtar.Extract(ar, "."); err != nil {
		log.Fatal(err)
	}
}

func ExampleFromDir() {
	ar, err := txtar.FromDir("templates")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(string(txtar.Format(ar)))
}
