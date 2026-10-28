// © 2024 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

// Package version reads version and build details from the running program.
package version

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
)

// Info is the version and build information of the current binary.
type Info struct {
	// Name is the command name derived from the build import path.
	Name string `json:"name"`
	// Version is the main module version, "git" for a local VCS build, or empty.
	Version string `json:"version"`
	// Commit is the VCS revision, shortened to eight characters by Version.
	Commit string `json:"commit"`
	// BuiltAt is the VCS commit time recorded in vcs.time.
	BuiltAt string `json:"built_at"`
	// Dirty reports uncommitted VCS changes when the binary was built.
	Dirty bool `json:"dirty"`
	// Go is BuildInfo.GoVersion with its leading "go" removed.
	Go string `json:"go"`
	// OS is the build's target operating system.
	OS string `json:"os"`
	// Arch is the build's target architecture.
	Arch string `json:"arch"`
	// ModuleName identifies go.astrophena.name/* and go.home.astrophena.name/* repos.
	ModuleName string `json:"module_name"`
}

// String formats the build information for display, ending with a newline.
// A "git" version with a commit is formatted as "git-<commit>", followed by
// "-dirty" if Dirty is true.
func (i Info) String() string {
	var sb strings.Builder

	ver := i.Version
	if ver == "git" && i.Commit != "" {
		ver = "git-" + i.Commit
		if i.Dirty {
			ver += "-dirty"
		}
	}
	if i.Version != "" {
		sb.WriteString(i.Name)
		sb.WriteString(" ")
		sb.WriteString(ver)
	} else {
		sb.WriteString(i.Name)
	}
	sb.WriteString("\n")

	sb.WriteString("built with Go ")
	sb.WriteString(i.Go)
	sb.WriteString(", ")
	sb.WriteString(i.OS)
	sb.WriteString("/")
	sb.WriteString(i.Arch)
	sb.WriteString("\n")
	if i.BuiltAt != "" {
		sb.WriteString("built at ")
		sb.WriteString(i.BuiltAt)
	}
	sb.WriteString("\n")

	return strings.TrimSpace(sb.String()) + "\n"
}

// CmdName returns the command name from its build import path. In tests, it
// uses the executable name if the build path gives no name.
func CmdName() string { return info().Name }

// Version returns the running binary's cached build information. Local module
// builds use "git" as the version when VCS information is present, or an empty
// version when it is absent. Version panics if the binary has no build information.
func Version() Info { return info() }

// UserAgent returns "name/version (+https://astrophena.name/bleep-bloop)".
// For a development build with a VCS revision, version is the shortened commit.
func UserAgent() string { return userAgent(Version()) }

func userAgent(i Info) string {
	ver := i.Version
	if i.Version == "git" && i.Commit != "" {
		ver = i.Commit
	}
	return i.Name + "/" + ver + " (+https://astrophena.name/bleep-bloop)"
}

var (
	loadFunc = debug.ReadBuildInfo // used in tests

	info = sync.OnceValue(func() Info {
		return loadInfo(loadFunc)
	})
)

func loadInfo(buildinfo func() (*debug.BuildInfo, bool)) Info {
	bi, ok := buildinfo()
	if !ok {
		panic("build info is absent from binary; make sure you build it with module support")
	}

	i := &Info{
		Go: strings.TrimPrefix(bi.GoVersion, "go"),
	}

	i.Version = bi.Main.Version
	if i.Version == "(devel)" {
		i.Version = "git"
	}

	if strings.HasPrefix(bi.Path, "go.astrophena.name") || strings.HasPrefix(bi.Path, "go.home.astrophena.name") {
		if parts := strings.Split(bi.Path, "/"); len(parts) > 1 {
			i.ModuleName = parts[1]
		}
	}

	i.Name = strings.TrimPrefix(bi.Path, bi.Main.Path)
	if bi.Path == bi.Main.Path && i.ModuleName != "" {
		i.Name = i.ModuleName
	}
	// Use executable name as a last resort in tests.
	if testing.Testing() && i.Name == "" {
		exe, err := os.Executable()
		if err == nil {
			i.Name = filepath.Base(exe)
		}
	}
	i.Name = filepath.Base(i.Name)

	for _, s := range bi.Settings {
		switch s.Key {
		case "GOOS":
			i.OS = s.Value
		case "GOARCH":
			i.Arch = s.Value
		case "vcs.revision":
			i.Commit = s.Value
			if len(s.Value) >= 8 {
				i.Commit = s.Value[0:8]
			}
		case "vcs.modified":
			if s.Value == "true" {
				i.Dirty = true
			}
		case "vcs.time":
			i.BuiltAt = s.Value
		}
	}

	// If built without VCS info, fallback to an empty version.
	if i.Version == "git" && i.Commit == "" && i.BuiltAt == "" {
		i.Version = ""
	}

	return *i
}
