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

func ExampleKey_ValueOk() {
	key := ctxkey.New("client.timeout", 5*time.Second)
	ctx := context.Background()
	fmt.Println(key.ValueOk(ctx))

	ctx = key.WithValue(ctx, 10*time.Second)
	fmt.Println(key.ValueOk(ctx))
	// Output:
	// 5s false
	// 10s true
}

func ExampleKey() {
	type peerInfo struct {
		Name string
	}
	var key ctxkey.Key[peerInfo]
	ctx := key.WithValue(context.Background(), peerInfo{
		Name: "Ada",
	})
	fmt.Println(key.Value(ctx).Name)
	// Output: Ada
}
