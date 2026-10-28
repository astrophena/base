// © 2024 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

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

// Case defines the inputs and expected results for one run of a [cli.App].
type Case[App cli.App] struct {
	// Args are the command-line arguments passed to the app.
	Args []string
	// Stdin supplies standard input. If nil, reads return io.EOF.
	Stdin io.Reader
	// Env supplies values for cli.Env.Getenv. Unlisted variables are empty.
	// It does not change or inherit the process environment.
	Env map[string]string
	// Parallel runs the case as a parallel subtest using [testing.T.Parallel].
	// Setup, input, and shared fixtures must be safe for concurrent use.
	Parallel bool
	// WantErr must match the returned error according to errors.Is.
	WantErr error
	// WantErrType must match the returned error according to errors.As.
	// Only its dynamic type is used; a typed nil pointer is valid.
	WantErrType error
	// WantNothingPrinted requires both stdout and stderr to be empty.
	WantNothingPrinted bool
	// WantInStdout must be a substring of stdout.
	WantInStdout string
	// WantInStderr must be a substring of stderr.
	WantInStderr string
	// CheckFunc checks the app after it runs. Nil skips the check.
	CheckFunc func(*testing.T, App)
	// CheckResult checks the captured output and returned error after CheckFunc.
	// Nil skips the check.
	CheckResult func(*testing.T, Result)
}

// Result holds the output and error from a single application run. The output
// streams are snapshots taken after [cli.Run] returns.
type Result struct {
	Stdout string
	Stderr string
	Err    error
}

// Run calls setup to create a fresh app for each case, then runs it through
// [cli.Run] and checks the result. Cases run sequentially unless [Case.Parallel]
// is set. Each case gets a child of [testing.T.Context], canceled before cleanup.
//
// An error fails the case unless it matches [Case.WantErr] or [Case.WantErrType].
// If both are set, both must match. Capture supports concurrent writes and ends
// when cli.Run returns. [Case.CheckFunc] and [Case.CheckResult] run after the
// built-in checks, even when those checks fail.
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
