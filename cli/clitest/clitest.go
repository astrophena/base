// © 2024 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

// Package clitest provides utilities for testing command-line applications.
package clitest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"

	"go.astrophena.name/base/cli"
)

// Case represents a single test case for an application implementing [cli.App].
type Case[App cli.App] struct {
	// Args are the command-line arguments to pass to the application.
	Args []string
	// Stdin supplies standard input. If nil, reads return [io.EOF].
	Stdin io.Reader
	// Env supplies values for [cli.Env.Getenv]. Unlisted variables are empty.
	// It does not change or inherit the process environment.
	Env map[string]string
	// Parallel runs the case in parallel with other parallel subtests. Setup,
	// input, and shared fixtures must be safe for concurrent use. As with
	// [testing.T.Parallel], the case cannot use [testing.T.Setenv] or
	// [testing.T.Chdir].
	Parallel bool
	// WantErr is the expected error to be returned by the application, checked
	// with [errors.Is].
	WantErr error
	// WantErrType is the expected type of the error to be returned by the
	// application, checked with [errors.As]. Only its dynamic type is used;
	// a typed nil pointer is valid.
	WantErrType error
	// WantNothingPrinted indicates that no output should be printed to stdout or
	// stderr.
	WantNothingPrinted bool
	// WantInStdout is the expected substring to be present in the stdout output.
	WantInStdout string
	// WantInStderr is the expected substring to be present in the stderr output.
	WantInStderr string
	// CheckFunc is an optional function to perform additional checks after the
	// application has run.
	CheckFunc func(*testing.T, App)
	// CheckResult is an optional function to check captured output and the
	// returned error. It runs after [Case.CheckFunc].
	CheckResult func(*testing.T, Result)
}

// Result holds the output and error from a single application run. The output
// streams are snapshots taken after [cli.Run] returns.
type Result struct {
	Stdout string
	Stderr string
	Err    error
}

// Run runs the test cases, calling setup once for each case to create an
// application. Cases run sequentially unless [Case.Parallel] is set. Each case
// receives a context derived from [testing.T.Context] and canceled before its
// cleanup.
//
// An error fails the case unless [Case.WantErr] or [Case.WantErrType] is set.
// If both are set, both must match. Output capture supports concurrent writes and
// includes output written before [cli.Run] returns. [Case.CheckFunc] and
// [Case.CheckResult] run after the built-in checks, including when those checks
// fail.
func Run[App cli.App](t *testing.T, setup func(*testing.T) App, cases map[string]Case[App]) {
	t.Helper()
	RunContext(t.Context(), t, setup, cases)
}

// RunContext runs test cases like [Run], using a child of ctx for each case. Each
// child context is canceled after the case's checks and before its cleanup.
func RunContext[App cli.App](ctx context.Context, t *testing.T, setup func(*testing.T) App, cases map[string]Case[App]) {
	t.Helper()

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Helper()
			if tc.Parallel {
				t.Parallel()
			}

			ctx, cancel := context.WithCancel(ctx)
			defer cancel()

			app := setup(t)

			stdin := tc.Stdin
			if stdin == nil {
				stdin = strings.NewReader("")
			}

			var stdout, stderr buffer
			env := &cli.Env{
				Args:   tc.Args,
				Getenv: func(name string) string { return tc.Env[name] },
				Stdin:  stdin,
				Stdout: &stdout,
				Stderr: &stderr,
			}

			err := cli.Run(cli.WithEnv(ctx, env), app)
			result := Result{
				Stdout: stdout.String(),
				Stderr: stderr.String(),
				Err:    err,
			}

			if tc.WantErr == nil && tc.WantErrType == nil && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if tc.WantErr != nil && !errors.Is(err, tc.WantErr) {
				t.Errorf("error = %v; want error matching %v", err, tc.WantErr)
			}
			if tc.WantErrType != nil {
				target := reflect.New(reflect.TypeOf(tc.WantErrType)).Interface()
				if !errors.As(err, target) {
					t.Errorf("error = %v (%T); want error type %T", err, err, tc.WantErrType)
				}
			}

			if tc.WantNothingPrinted {
				if result.Stdout != "" {
					t.Errorf("stdout must be empty, got: %q", result.Stdout)
				}
				if result.Stderr != "" {
					t.Errorf("stderr must be empty, got: %q", result.Stderr)
				}
			}

			if tc.WantInStdout != "" && !strings.Contains(result.Stdout, tc.WantInStdout) {
				t.Errorf("stdout must contain %q, got: %q", tc.WantInStdout, result.Stdout)
			}
			if tc.WantInStderr != "" && !strings.Contains(result.Stderr, tc.WantInStderr) {
				t.Errorf("stderr must contain %q, got: %q", tc.WantInStderr, result.Stderr)
			}

			if tc.CheckFunc != nil {
				tc.CheckFunc(t, app)
			}
			if tc.CheckResult != nil {
				tc.CheckResult(t, result)
			}
		})
	}
}

type buffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
