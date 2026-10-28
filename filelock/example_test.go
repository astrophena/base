// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package filelock_test

import (
	"errors"
	"fmt"
	"log"

	"go.astrophena.name/base/filelock"
)

func ExampleAcquire() {
	lock, err := filelock.Acquire("worker.lock")
	if errors.Is(err, filelock.ErrLocked) {
		log.Print("another worker is running")
		return
	}
	if err != nil {
		log.Fatal(err)
	}
	defer lock.Close()

	fmt.Println("worker started")
}
