// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package ctxkey_test

import (
	"context"
	"fmt"
	"time"

	"go.astrophena.name/base/ctxkey"
)

var timeoutKey = ctxkey.New("client.timeout", 5*time.Second)

func ExampleNew() {
	ctx := timeoutKey.WithValue(context.Background(), 10*time.Second)
	fmt.Println(timeoutKey.Value(ctx))
	// Output: 10s
}
