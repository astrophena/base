// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package sse_test

import (
	"log"
	"net/http"

	"go.astrophena.name/base/web/sse"
)

func ExampleStreamer() {
	stream := sse.NewStreamer()
	mux := http.NewServeMux()
	mux.Handle("GET /events", stream)
	mux.HandleFunc("POST /update", func(w http.ResponseWriter, r *http.Request) {
		if err := stream.SendJSON("update", map[string]int{"jobs": 3}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := http.ListenAndServe("localhost:3000", mux); err != nil {
		log.Fatal(err)
	}
}
