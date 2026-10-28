// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package progressbar_test

import (
	"crypto/sha256"
	"errors"
	"log"
	"os"

	"go.astrophena.name/base/cli"
	"go.astrophena.name/base/cli/progressbar"
)

func Example() {
	if err := checksumFiles([]string{"config.json", "settings.json"}); err != nil {
		log.Fatal(err)
	}
}

func checksumFiles(names []string) (err error) {
	bar := progressbar.New(os.Stdout, len(names), cli.IsTerminal(int(os.Stdout.Fd())))
	bar.Start()
	defer func() { err = errors.Join(err, bar.Stop(err != nil)) }()

	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		bar.Printf("%x  %s", sha256.Sum256(data), name)
		bar.Increment()
	}
	return nil
}
