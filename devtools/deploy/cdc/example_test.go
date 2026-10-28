// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package cdc_test

import (
	"context"
	"encoding/json"
	"log"
	"os"

	"go.astrophena.name/base/devtools/deploy/cdc"
)

func ExampleNewIndex() {
	artifact, err := os.Open("kernel")
	if err != nil {
		log.Fatal(err)
	}
	defer artifact.Close()

	file, err := cdc.Split(context.Background(), artifact)
	if err != nil {
		log.Fatal(err)
	}
	index := cdc.NewIndex("kernel", file)
	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("kernel"+cdc.IndexSuffix, data, 0o644); err != nil {
		log.Fatal(err)
	}
}
