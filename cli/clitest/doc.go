// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

// Package clitest tests command-line applications built with cli.
//
// This test exercises the greeting app from [cli.Main]'s example:
//
//	func TestGreeting(t *testing.T) {
//		setup := func(t *testing.T) *app { return new(app) }
//
//		clitest.Run(t, setup, map[string]clitest.Case[*app]{
//			"default": {WantInStdout: "Hello, world!"},
//			"named": {
//				Args:         []string{"-name", "Go"},
//				WantInStdout: "Hello, Go!",
//			},
//		})
//	}
package clitest
