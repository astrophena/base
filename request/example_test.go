// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package request_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"go.astrophena.name/base/request"
)

func ExampleMake() {
	type user struct {
		Name string
	}

	u, err := request.Make[user](context.Background(), request.Params{
		URL: "https://example.com/user",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(u.Name)
}

func ExampleMake_post() {
	type user struct {
		Name string
	}

	u, err := request.Make[user](context.Background(), request.Params{
		Method:         http.MethodPost,
		URL:            "https://example.com/users",
		Body:           map[string]string{"name": "Ada"},
		WantStatusCode: http.StatusCreated,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(u.Name)
}

func ExampleStatusError() {
	_, err := request.Make[request.IgnoreResponse](context.Background(), request.Params{
		URL: "https://example.com/user",
	})
	var status *request.StatusError
	if errors.As(err, &status) {
		fmt.Printf("HTTP %d: %s\n", status.StatusCode, status.Body)
	} else if err != nil {
		log.Fatal(err)
	}
}
