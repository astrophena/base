// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package service_test

import (
	"context"
	"net/http"

	"go.astrophena.name/base/web"
	"go.astrophena.name/base/web/service"
)

func Example() { service.Run(new(helloService)) }

type helloService struct{}

func (s *helloService) PublicEndpoint(ctx context.Context) (*service.EndpointConfig, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) {
		web.RespondJSON(w, map[string]string{"message": "hello"})
	})
	return &service.EndpointConfig{
		Mux: mux,
	}, nil
}
