// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package web_test

import (
	"context"
	"net/http"

	"go.astrophena.name/base/cli"
	"go.astrophena.name/base/web"
)

func ExampleServer() { cli.Main(cli.AppFunc(serve)) }

func serve(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) {
		web.RespondJSON(w, map[string]string{"message": "hello"})
	})

	server := &web.Server{
		Addr: "localhost:3000",
		Mux:  mux,
	}
	return server.ListenAndServe(ctx)
}
