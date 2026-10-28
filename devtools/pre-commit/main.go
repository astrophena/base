// © 2025 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"go.astrophena.name/base/cli"
	"go.astrophena.name/base/cli/progressbar"
	"go.astrophena.name/base/txtar"
)

const hookShellScript = `#!/bin/sh
echo "==> Running pre-commit check..."
go tool pre-commit
`

type check struct {
	Run      []string `json:"run"`
	SkipInCI bool     `json:"skip_in_ci"`
	OnlyInCI bool     `json:"only_in_ci"`
}

func loadChecks() ([]check, error) {
	ar, err := txtar.ParseFile(filepath.Join(".devtools", "config.txtar"))
	if err != nil {
		return nil, err
	}
	var checks []check
	for _, f := range ar.Files {
		if f.Name == "pre-commit.json" {
			if err := json.Unmarshal(f.Data, &checks); err != nil {
				return nil, err
			}
		}
	}
	return checks, nil
}

func (c check) run(ctx context.Context) error {
	if len(c.Run) == 0 {
		return errors.New("check has an empty 'run' field")
	}
	var buf bytes.Buffer
	cmd := exec.CommandContext(ctx, c.Run[0], c.Run[1:]...)
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("check %q failed: %w:\n%v", c.Run, err, buf.String())
	}
	return nil
}

func main() { cli.Main(cli.AppFunc(realMain)) }

func realMain(ctx context.Context) (err error) {
	if _, err := os.Stat(".git"); err != nil {
		return fmt.Errorf("run from the repository root: %w", err)
	}
	env := cli.GetEnv(ctx)

	checks, err := loadChecks()
	if err != nil {
		return err
	}

	isCI := env.Getenv("CI") == "true"

	if !isCI {
		hookPath := filepath.Join(".git", "hooks", "pre-commit")
		if _, err := os.Stat(hookPath); errors.Is(err, fs.ErrNotExist) {
			if err := os.WriteFile(hookPath, []byte(hookShellScript), 0o755); err != nil {
				return err
			}
		}
	}

	var interactive bool
	if !isCI {
		if f, ok := env.Stdout.(*os.File); ok {
			interactive = cli.IsTerminal(int(f.Fd()))
		}
	}

	var checksToRun []check
	for _, c := range checks {
		if isCI && c.SkipInCI {
			continue
		}
		if !isCI && c.OnlyInCI {
			continue
		}
		checksToRun = append(checksToRun, c)
	}

	totalChecks := len(checksToRun)
	if totalChecks == 0 {
		return nil
	}
	bar := progressbar.New(env.Stdout, totalChecks, interactive)
	bar.Start()
	defer func() {
		if stopErr := bar.Stop(err != nil); stopErr != nil {
			err = errors.Join(err, fmt.Errorf("write progress: %w", stopErr))
		}
	}()

	for i, c := range checksToRun {
		command := strings.Join(c.Run, " ")
		if interactive {
			bar.SetTitle("Running check " + command)
		} else {
			bar.Printf("[%d/%d] Running check %s", i+1, totalChecks, command)
		}

		if err := c.run(ctx); err != nil {
			return err
		}
		bar.Increment()
	}

	if interactive {
		bar.SetTitle("All checks passed.")
	} else {
		bar.Printf("[%d/%d] All checks passed.", totalChecks, totalChecks)
	}

	return nil
}
