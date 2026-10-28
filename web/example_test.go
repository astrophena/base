// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package web_test

import (
	"fmt"
	"net/http"

	"go.astrophena.name/base/web"
)

func ExampleRespondJSON() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) {
		web.RespondJSON(w, map[string]string{"message": "hello"})
	})
}

func ExampleRespondJSONError() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		err := fmt.Errorf("%w: user %s", web.ErrNotFound, r.PathValue("id"))
		web.RespondJSONError(w, r, err)
	})
}
