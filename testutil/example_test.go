// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package testutil_test

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	"go.astrophena.name/base/testutil"
)

func ExampleMockHTTPClient() {
	client := testutil.MockHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "Hello!")
	}))
	resp, err := client.Get("https://example.com/greeting")
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()

	if _, err := io.Copy(os.Stdout, resp.Body); err != nil {
		log.Fatal(err)
	}
	// Output: Hello!
}
