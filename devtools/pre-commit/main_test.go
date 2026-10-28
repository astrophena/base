// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.astrophena.name/base/cli"
	"go.astrophena.name/base/cli/clitest"
	"go.astrophena.name/base/testutil"
	"go.astrophena.name/base/txtar"
)

func TestCheckProcess(t *testing.T) {
	i := slices.Index(os.Args, "precommit-helper")
	if i < 0 {
		return
	}
	label, path := os.Args[i+1], os.Args[i+2]
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := fmt.Fprintln(f, label)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		t.Fatal(err)
	}
	if label == "fail" {
		fmt.Fprintln(os.Stderr, "check diagnostics")
		os.Exit(7)
	}
}

func helperCheck(t *testing.T, label, logPath string) check {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return check{
		Run: []string{executable, "-test.run=^TestCheckProcess$", "--", "precommit-helper", label, logPath},
	}
}

func setupRepo(t *testing.T, checks []check) {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{".git/hooks", ".devtools"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.Marshal(checks)
	if err != nil {
		t.Fatal(err)
	}
	ar := &txtar.Archive{
		Files: []txtar.File{
			{
				Name: "pre-commit.json",
				Data: data,
			},
		},
	}
	if err := os.WriteFile(filepath.Join(root, ".devtools", "config.txtar"), txtar.Format(ar), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRealMainPlainOutput(t *testing.T) {
	for name, isCI := range map[string]bool{"redirected": false, "CI": true} {
		t.Run(name, func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "checks.log")
			common := helperCheck(t, "common", logPath)
			local := helperCheck(t, "local", logPath)
			local.SkipInCI = true
			ci := helperCheck(t, "CI", logPath)
			ci.OnlyInCI = true
			setupRepo(t, []check{common, local, ci})
			last, wantLog := local, "common\nlocal\n"
			if isCI {
				last, wantLog = ci, "common\nCI\n"
			}
			want := fmt.Sprintf("[1/2] Running check %s\n[2/2] Running check %s\n[2/2] All checks passed.\n",
				strings.Join(common.Run, " "), strings.Join(last.Run, " "))
			clitest.Run(t, func(t *testing.T) cli.AppFunc { return realMain }, map[string]clitest.Case[cli.AppFunc]{
				"checks": {
					Env: map[string]string{"CI": fmt.Sprint(isCI)},
					CheckResult: func(t *testing.T, result clitest.Result) {
						testutil.AssertEqual(t, result.Stdout, want)
						testutil.AssertEqual(t, result.Stderr, "")
						testutil.AssertEqual(t, readFile(t, logPath), wantLog)
					},
				},
			})
			hookPath := filepath.Join(".git", "hooks", "pre-commit")
			if !isCI {
				testutil.AssertEqual(t, readFile(t, hookPath), hookShellScript)
			} else if _, err := os.Stat(hookPath); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("CI hook stat error = %v; want file absent", err)
			}
		})
	}
}

func TestRealMainNoChecks(t *testing.T) {
	setupRepo(t, nil)
	clitest.Run(t, func(t *testing.T) cli.AppFunc { return realMain }, map[string]clitest.Case[cli.AppFunc]{
		"empty": {
			WantNothingPrinted: true,
		},
	})
}

func TestRealMainFailure(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "checks.log")
	first := helperCheck(t, "first", logPath)
	fail := helperCheck(t, "fail", logPath)
	setupRepo(t, []check{first, fail, helperCheck(t, "unreachable", logPath)})
	clitest.Run(t, func(t *testing.T) cli.AppFunc { return realMain }, map[string]clitest.Case[cli.AppFunc]{
		"failed check": {
			WantErrType: &exec.ExitError{},
			CheckResult: func(t *testing.T, result clitest.Result) {
				want := fmt.Sprintf("[1/3] Running check %s\n[2/3] Running check %s\n",
					strings.Join(first.Run, " "), strings.Join(fail.Run, " "))
				testutil.AssertEqual(t, result.Stdout, want)
				testutil.AssertEqual(t, result.Stderr, "")
				if !strings.Contains(result.Err.Error(), "check diagnostics") {
					t.Errorf("error lost check diagnostics: %v", result.Err)
				}
				testutil.AssertEqual(t, readFile(t, logPath), "first\nfail\n")
			},
		},
	})
}

type errorWriter struct {
	err error
}

func (w errorWriter) Write([]byte) (int, error) { return 0, w.err }

func TestRealMainOutputError(t *testing.T) {
	for name, fails := range map[string]bool{"successful check": false, "failed check": true} {
		t.Run(name, func(t *testing.T) {
			label := "pass"
			if fails {
				label = "fail"
			}
			setupRepo(t, []check{helperCheck(t, label, filepath.Join(t.TempDir(), "checks.log"))})
			errWrite := errors.New("output unavailable")
			tc := clitest.Case[cli.AppFunc]{
				WantErr: errWrite,
			}
			if fails {
				tc.WantErrType = &exec.ExitError{}
			}
			clitest.Run(t, func(t *testing.T) cli.AppFunc {
				return func(ctx context.Context) error {
					cli.GetEnv(ctx).Stdout = errorWriter{
						errWrite,
					}
					return realMain(ctx)
				}
			}, map[string]clitest.Case[cli.AppFunc]{"output error": tc})
		})
	}
}

func TestRealMainTerminal(t *testing.T) {
	oldIsTerminal := cli.IsTerminal
	cli.IsTerminal = func(int) bool { return true }
	t.Cleanup(func() { cli.IsTerminal = oldIsTerminal })

	cases := map[string]struct {
		isCI  bool
		fails bool
	}{
		"complete": {},
		"failed": {
			fails: true,
		},
		"CI": {
			isCI: true,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			label := "pass"
			if tc.fails {
				label = "fail"
			}
			setupRepo(t, []check{helperCheck(t, label, filepath.Join(t.TempDir(), "checks.log"))})
			out, err := os.CreateTemp(t.TempDir(), "stdout")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { out.Close() })
			c := clitest.Case[cli.AppFunc]{
				Env: map[string]string{"CI": fmt.Sprint(tc.isCI)},
			}
			if tc.fails {
				c.WantErrType = &exec.ExitError{}
			}
			clitest.Run(t, func(t *testing.T) cli.AppFunc {
				return func(ctx context.Context) error {
					cli.GetEnv(ctx).Stdout = out
					return realMain(ctx)
				}
			}, map[string]clitest.Case[cli.AppFunc]{"terminal": c})
			output := readFile(t, out.Name())
			if tc.isCI {
				if strings.ContainsAny(output, "\r\033") || !strings.Contains(output, "[1/1] All checks passed.\n") {
					t.Errorf("unexpected CI output: %q", output)
				}
				return
			}
			_, frame, _ := strings.CutLast(output, "\r")
			want := "All checks passed."
			if tc.fails {
				want = "✗︎"
			}
			if !strings.Contains(frame, want) || !strings.HasSuffix(frame, "\033[K\n") {
				t.Errorf("unexpected final terminal frame: %q", frame)
			}
		})
	}
}
