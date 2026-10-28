// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package rr_test

import (
	"errors"
	"io"
	"log"
	"net/http"
	"os"

	"go.astrophena.name/base/rr"
)

func ExampleOpen() {
	if err := replayGreeting(); err != nil {
		log.Fatal(err)
	}
}

func replayGreeting() (err error) {
	trace, err := rr.Open("testdata/example.httprr", http.DefaultTransport)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, trace.Close()) }()

	trace.ScrubReq(func(r *http.Request) error {
		r.Header.Del("Authorization")
		return nil
	})

	resp, err := trace.Client().Get("https://example.com/greeting")
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	_, err = io.Copy(os.Stdout, resp.Body)
	return err
}
