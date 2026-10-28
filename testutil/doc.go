// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

// Package testutil compares test results and runs tests from file fixtures.
//
// This test checks an existing formatDir function against file-tree fixtures:
//
//	var update = flag.Bool("update", false, "update golden files")
//
//	func TestFormat(t *testing.T) {
//		testutil.RunGolden(t, "testdata/*.txtar", func(t *testing.T, path string) []byte {
//			ar, err := txtar.ParseFile(path)
//			if err != nil {
//				t.Fatal(err)
//			}
//
//			dir := t.TempDir()
//			testutil.ExtractTxtar(t, ar, dir)
//			if err := formatDir(dir); err != nil {
//				t.Fatal(err)
//			}
//			return testutil.BuildTxtar(t, dir)
//		}, *update)
//	}
//
// Each input has a .golden file with the same stem. Update the expected output with:
//
//	$ go test -run TestFormat -update
//
// Review the changes, then rerun without -update.
package testutil
