// © 2025 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package clitest_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.astrophena.name/base/cli"
	"go.astrophena.name/base/cli/clitest"
	"go.astrophena.name/base/testutil"
)

var (
	// errTest is a sentinel error for testing WantErr.
	errTest = errors.New("test error")
	// errWrapper is an error that wraps errTest.
	errWrapper = fmt.Errorf("wrapped: %w", errTest)
)

// customError is a unique error type for testing WantErrType.
type customError struct {
	msg string
}

func (e *customError) Error() string { return e.msg }

type valueError string

func (e valueError) Error() string { return string(e) }

type asError struct{}

func (asError) Error() string { return "converted error" }

func (asError) As(target any) bool {
	p, ok := target.(**customError)
	if ok {
		*p = &customError{
			msg: "converted error",
		}
	}
	return ok
}

// testApp is a mock cli.App used for testing. Its behavior is controlled
// by the command-line arguments it receives.
type testApp struct {
	ran bool
}

// Run executes the mock application's logic.
func (a *testApp) Run(ctx context.Context) error {
	a.ran = true
	env := cli.GetEnv(ctx)

	// Based on the first argument, perform a specific action.
	if len(env.Args) > 0 {
		switch env.Args[0] {
		case "error_is":
			return errWrapper
		case "error_as":
			return &customError{
				msg: "custom error",
			}
		case "print_stdout":
			fmt.Fprint(env.Stdout, "hello from stdout")
		case "print_stderr":
			fmt.Fprint(env.Stderr, "hello from stderr")
		case "read_stdin":
			data, _ := io.ReadAll(env.Stdin)
			fmt.Fprint(env.Stdout, string(data))
		case "read_env":
			fmt.Fprint(env.Stdout, env.Getenv("TEST_VAR"))
		}
	}

	return nil
}

func TestRun(t *testing.T) {
	t.Parallel()

	setup := func(t *testing.T) *testApp {
		return &testApp{}
	}

	var checkFuncRan bool
	cases := map[string]clitest.Case[*testApp]{
		"nothing printed": {
			Args:               []string{},
			WantNothingPrinted: true,
		},
		"stdout": {
			Args:         []string{"print_stdout"},
			WantInStdout: "hello from stdout",
		},
		"stderr": {
			Args:         []string{"print_stderr"},
			WantInStderr: "hello from stderr",
		},
		"stdin": {
			Args:         []string{"read_stdin"},
			Stdin:        strings.NewReader("hello from stdin"),
			WantInStdout: "hello from stdin",
		},
		"env": {
			Args:         []string{"read_env"},
			Env:          map[string]string{"TEST_VAR": "hello from env"},
			WantInStdout: "hello from env",
		},
		"WantErr with errors.Is": {
			Args:    []string{"error_is"},
			WantErr: errTest,
		},
		"WantErrType with errors.As": {
			Args:        []string{"error_as"},
			WantErrType: &customError{},
		},
		"CheckFunc": {
			Args: []string{},
			CheckFunc: func(t *testing.T, a *testApp) {
				checkFuncRan = true
				if !a.ran {
					t.Error("application did not run")
				}
			},
		},
	}

	clitest.Run(t, setup, cases)
	if !checkFuncRan {
		t.Error("CheckFunc did not run")
	}
}

func TestRunErrorTypes(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		err      error
		wantErr  error
		wantType error
	}{
		"typed nil target": {
			err: &customError{
				msg: "custom error",
			},
			wantType: (*customError)(nil),
		},
		"wrapped": {
			err: fmt.Errorf("wrapped: %w", &customError{
				msg: "custom error",
			}),
			wantType: &customError{},
		},
		"joined": {
			err: errors.Join(errTest, &customError{
				msg: "custom error",
			}),
			wantType: &customError{},
		},
		"custom As": {
			err:      asError{},
			wantType: &customError{},
		},
		"value": {
			err:      valueError("value error"),
			wantType: valueError(""),
		},
		"both expectations": {
			err: errors.Join(errWrapper, &customError{
				msg: "custom error",
			}),
			wantErr:  errTest,
			wantType: &customError{},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			clitest.Run(t, func(t *testing.T) cli.AppFunc {
				return func(context.Context) error { return tc.err }
			}, map[string]clitest.Case[cli.AppFunc]{
				"error": {
					WantErr:     tc.wantErr,
					WantErrType: tc.wantType,
				},
			})
		})
	}
}

func TestRunResult(t *testing.T) {
	t.Parallel()

	var checked bool
	clitest.Run(t, func(t *testing.T) cli.AppFunc {
		return func(ctx context.Context) error {
			fmt.Fprintln(cli.GetEnv(ctx).Stdout, "complete output")
			return errTest
		}
	}, map[string]clitest.Case[cli.AppFunc]{
		"result": {
			WantErr: errTest,
			CheckResult: func(t *testing.T, result clitest.Result) {
				checked = true
				testutil.AssertEqual(t, result, clitest.Result{
					Stdout: "complete output\n",
					Stderr: "",
					Err:    errTest,
				})
			},
		},
	})
	if !checked {
		t.Error("CheckResult did not run")
	}
}

func TestRunSequential(t *testing.T) {
	active := true
	defer func() { active = false }()

	var runs int
	clitest.Run(t, func(t *testing.T) cli.AppFunc {
		t.Setenv("CLITEST_PROCESS_ENV", "host value")
		dir := t.TempDir()
		t.Chdir(dir)
		return func(ctx context.Context) error {
			runs++
			if !active {
				t.Error("parent resource already closed")
			}
			wd, err := os.Getwd()
			if err != nil {
				return err
			}
			testutil.AssertEqual(t, wd, dir)
			testutil.AssertEqual(t, os.Getenv("CLITEST_PROCESS_ENV"), "host value")
			testutil.AssertEqual(t, cli.GetEnv(ctx).Getenv("CLITEST_PROCESS_ENV"), "")
			return nil
		}
	}, map[string]clitest.Case[cli.AppFunc]{
		"first":  {},
		"second": {},
	})
	testutil.AssertEqual(t, runs, 2)
}

func TestRunParallel(t *testing.T) {
	t.Parallel()

	var runs atomic.Int32
	t.Run("cases", func(t *testing.T) {
		clitest.Run(t, func(t *testing.T) cli.AppFunc {
			runs.Add(1)
			return func(context.Context) error { return nil }
		}, map[string]clitest.Case[cli.AppFunc]{
			"first": {
				Parallel: true,
			},
			"second": {
				Parallel: true,
			},
		})
		testutil.AssertEqual(t, runs.Load(), int32(0))
	})
	testutil.AssertEqual(t, runs.Load(), int32(2))
}

func TestRunConcurrentOutput(t *testing.T) {
	t.Parallel()

	clitest.Run(t, func(t *testing.T) cli.AppFunc {
		return func(ctx context.Context) error {
			env := cli.GetEnv(ctx)
			var wg sync.WaitGroup
			for range 4 {
				wg.Go(func() {
					for range 100 {
						fmt.Fprintln(env.Stdout, "stdout")
						fmt.Fprintln(env.Stderr, "stderr")
					}
				})
			}
			wg.Wait()
			return nil
		}
	}, map[string]clitest.Case[cli.AppFunc]{
		"writers": {
			CheckResult: func(t *testing.T, result clitest.Result) {
				testutil.AssertEqual(t, result, clitest.Result{
					Stdout: strings.Repeat("stdout\n", 400),
					Stderr: strings.Repeat("stderr\n", 400),
				})
			},
		},
	})
}

func TestRunContext(t *testing.T) {
	t.Parallel()

	type key struct{}
	ctx := context.WithValue(t.Context(), key{}, "test value")
	clitest.RunContext(ctx, t, func(t *testing.T) cli.AppFunc {
		return func(ctx context.Context) error {
			testutil.AssertEqual(t, ctx.Value(key{}), "test value")
			return nil
		}
	}, map[string]clitest.Case[cli.AppFunc]{"values": {}})
}

func TestRunCanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	clitest.RunContext(ctx, t, func(t *testing.T) cli.AppFunc {
		return func(ctx context.Context) error { return ctx.Err() }
	}, map[string]clitest.Case[cli.AppFunc]{
		"canceled": {
			WantErr: context.Canceled,
		},
	})
}

func TestRunContextDeadline(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer cancel()
	clitest.RunContext(ctx, t, func(t *testing.T) cli.AppFunc {
		return func(ctx context.Context) error { return ctx.Err() }
	}, map[string]clitest.Case[cli.AppFunc]{
		"expired": {
			WantErr: context.DeadlineExceeded,
		},
	})
}

func TestRunContextLifetime(t *testing.T) {
	t.Parallel()

	clitest.Run(t, func(t *testing.T) cli.AppFunc {
		return func(ctx context.Context) error {
			if ctx.Done() == nil {
				t.Error("context has no cancellation signal")
			}
			testutil.AssertEqual(t, ctx.Err(), nil)
			t.Cleanup(func() {
				testutil.AssertEqual(t, ctx.Err(), context.Canceled)
			})
			return nil
		}
	}, map[string]clitest.Case[cli.AppFunc]{"lifetime": {}})
}

func TestRunFailures(t *testing.T) {
	cases := map[string]struct {
		err    error
		stdout string
		stderr string
		tc     clitest.Case[cli.AppFunc]
		want   string
	}{
		"unexpected error": {
			err: errTest,
			tc: clitest.Case[cli.AppFunc]{
				WantNothingPrinted: true,
			},
			want: "unexpected error: test error",
		},
		"missing error": {
			tc: clitest.Case[cli.AppFunc]{
				WantErr: errTest,
			},
			want: "error = <nil>; want error matching test error",
		},
		"wrong error": {
			err: errors.New("other error"),
			tc: clitest.Case[cli.AppFunc]{
				WantErr: errTest,
			},
			want: "error = other error; want error matching test error",
		},
		"missing error type": {
			tc: clitest.Case[cli.AppFunc]{
				WantErrType: (*customError)(nil),
			},
			want: "error = <nil> (<nil>); want error type *clitest_test.customError",
		},
		"wrong error type": {
			err: errTest,
			tc: clitest.Case[cli.AppFunc]{
				WantErrType: &customError{},
			},
			want: "want error type *clitest_test.customError",
		},
		"both require Is": {
			err: &customError{},
			tc: clitest.Case[cli.AppFunc]{
				WantErr:     errTest,
				WantErrType: &customError{},
			},
			want: "want error matching test error",
		},
		"both require As": {
			err: errTest,
			tc: clitest.Case[cli.AppFunc]{
				WantErr:     errTest,
				WantErrType: &customError{},
			},
			want: "want error type *clitest_test.customError",
		},
		"stdout substring": {
			stdout: "actual stdout",
			tc: clitest.Case[cli.AppFunc]{
				WantInStdout: "expected stdout",
			},
			want: `stdout must contain "expected stdout", got: "actual stdout"`,
		},
		"stderr substring": {
			stderr: "actual stderr",
			tc: clitest.Case[cli.AppFunc]{
				WantInStderr: "expected stderr",
			},
			want: `stderr must contain "expected stderr", got: "actual stderr"`,
		},
		"unexpected stdout": {
			stdout: "actual stdout",
			tc: clitest.Case[cli.AppFunc]{
				WantNothingPrinted: true,
			},
			want: `stdout must be empty, got: "actual stdout"`,
		},
		"unexpected stderr": {
			stderr: "actual stderr",
			tc: clitest.Case[cli.AppFunc]{
				WantNothingPrinted: true,
			},
			want: `stderr must be empty, got: "actual stderr"`,
		},
	}

	// Run failures in a child process so they do not fail the parent test.
	const childCaseEnv = "BASE_CLITEST_FAILURE_CASE"
	if name := os.Getenv(childCaseEnv); name != "" {
		tc, ok := cases[name]
		if !ok {
			t.Fatalf("unknown failure case %q", name)
		}
		tc.tc.CheckFunc = func(t *testing.T, app cli.AppFunc) { t.Log("CheckFunc ran") }
		tc.tc.CheckResult = func(t *testing.T, result clitest.Result) {
			t.Log("CheckResult ran")
			testutil.AssertEqual(t, result, clitest.Result{
				Stdout: tc.stdout,
				Stderr: tc.stderr,
				Err:    tc.err,
			})
		}
		clitest.Run(t, func(t *testing.T) cli.AppFunc {
			return func(ctx context.Context) error {
				env := cli.GetEnv(ctx)
				fmt.Fprint(env.Stdout, tc.stdout)
				fmt.Fprint(env.Stderr, tc.stderr)
				return tc.err
			}
		}, map[string]clitest.Case[cli.AppFunc]{name: tc.tc})
		return
	}

	t.Parallel()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.CommandContext(t.Context(), executable, "-test.run=^TestRunFailures$")
			cmd.Env = append(os.Environ(), childCaseEnv+"="+name)
			output, err := cmd.CombinedOutput()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
				t.Fatalf("child test error = %v; want exit status 1\n%s", err, output)
			}
			for _, want := range []string{tc.want, "CheckFunc ran", "CheckResult ran"} {
				if !strings.Contains(string(output), want) {
					t.Errorf("child output must contain %q, got:\n%s", want, output)
				}
			}
			if strings.Contains(string(output), "clitest.go:") {
				t.Errorf("failure points inside the helper:\n%s", output)
			}
		})
	}
}
