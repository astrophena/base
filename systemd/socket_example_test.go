// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package systemd_test

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"go.astrophena.name/base/systemd"
)

// The process must be started through systemd socket activation.
func ExampleSocket() {
	listener, err := systemd.Socket(context.Background(), "example.socket")
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "hello")
	})
	if err := http.Serve(listener, mux); err != nil {
		log.Print(err)
	}
}
