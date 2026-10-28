// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package syncx_test

import (
	"fmt"
	"log"
	"os"

	"go.astrophena.name/base/syncx"
)

func ExampleProtect() {
	counts := syncx.Protect(map[string]int{})
	counts.WriteAccess(func(m map[string]int) { m["jobs"]++ })
	counts.ReadAccess(func(m map[string]int) { fmt.Println(m["jobs"]) })
	// Output: 1
}

func ExampleLazy_GetErr() {
	var config syncx.Lazy[[]byte]
	data, err := config.GetErr(func() ([]byte, error) {
		return os.ReadFile("config.json")
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(string(data))
}

func ExampleMap_LoadOrStore() {
	var names syncx.Map[int, string]
	fmt.Println(names.LoadOrStore(1, "Ada"))
	fmt.Println(names.LoadOrStore(1, "Grace"))
	// Output:
	// Ada false
	// Ada true
}

func ExampleLimitedWaitGroup() {
	group := syncx.NewLimitedWaitGroup(2)
	results := make([]int, 4)
	for i := range results {
		group.Go(func() { results[i] = i * i })
	}
	group.Wait()
	fmt.Println(results)
	// Output: [0 1 4 9]
}
