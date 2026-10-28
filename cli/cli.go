// © 2024 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"runtime/pprof"
	"strings"
	"time"

	"go.astrophena.name/base/ctxkey"
	"go.astrophena.name/base/logger"
	"go.astrophena.name/base/syncx"
	"go.astrophena.name/base/version"

	"github.com/lmittmann/tint"
	"golang.org/x/term"
)

// Main runs app using the process arguments and standard streams.
// It sets up logging and cancels the context when an interrupt arrives.
//
// Main returns on success and exits with status 1 on any error, including
// [flag.ErrHelp] and [ErrExitVersion]. Errors already printed by flag parsing
// and ErrExitVersion are not printed again.
func Main(app App) {
	// Pre-parse flags to configure the logger before anything else.
	level := new(slog.LevelVar)
	level.Set(slog.LevelInfo) // Default.

	fs := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(logLevelFlag{
		level,
	}, "log-level", "Log level (debug, info, warn, error).")
	fs.Parse(os.Args[1:]) // Ignore errors; we only care about log-level.

	l := newLogger(os.Stderr, level)
	ctx := logger.Put(context.Background(), l)

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt)
	defer cancel()

	err := Run(ctx, app)
	if err == nil {
		return
	}

	if isPrintableError(err) {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(1)
}

type logLevelFlag struct {
	level *slog.LevelVar
}

func (v logLevelFlag) String() string {
	if v.level == nil {
		return slog.LevelInfo.String()
	}
	return v.level.Level().String()
}

func (v logLevelFlag) Set(s string) error {
	var l slog.Level
	if err := l.UnmarshalText([]byte(strings.ToLower(s))); err != nil {
		return fmt.Errorf("invalid log level %q: %w", s, err)
	}
	v.level.Set(l)
	return nil
}

type unprintableError struct {
	err error
}

func (e *unprintableError) Error() string { return e.err.Error() }
func (e *unprintableError) Unwrap() error { return e.err }

func isPrintableError(err error) bool {
	if errors.Is(err, flag.ErrHelp) {
		return false
	}
	var ue *unprintableError
	return !errors.As(err, &ue)
}

// ErrExitVersion is returned by [Run] after its -version flag prints build
// information to stderr. [Main] suppresses the error text and exits with status 1.
var ErrExitVersion = &unprintableError{
	errors.New("version flag exit"),
}

// ErrInvalidArgs reports invalid command-line arguments. Wrap it with details
// about the invalid argument.
var ErrInvalidArgs = errors.New("invalid arguments")

// App runs a command. Run receives the parsed arguments and streams through
// [GetEnv]. It must return when its context is canceled.
type App interface {
	Run(context.Context) error
}

// HasFlags is an [App] that can define its own command-line flags.
type HasFlags interface {
	App

	Flags(*flag.FlagSet)
}

// AppFunc adapts a function to [App].
type AppFunc func(context.Context) error

// Run calls f with ctx.
func (f AppFunc) Run(ctx context.Context) error {
	return f(ctx)
}

var envKey = ctxkey.New[*Env]("cli.Env", nil)

// GetEnv returns the environment stored in ctx, or [OSEnv] if none is set.
func GetEnv(ctx context.Context) *Env {
	if e, ok := envKey.ValueOk(ctx); ok {
		return e
	}
	return OSEnv()
}

// WithEnv returns a child of ctx with environment e.
func WithEnv(ctx context.Context, e *Env) context.Context { return envKey.WithValue(ctx, e) }

// Env holds a command's arguments, streams, and environment lookup.
// Start with [OSEnv] or set the streams and Getenv explicitly. [Run] replaces
// Args with the positional arguments after flag parsing. Do not share an Env
// between concurrent Run calls.
type Env struct {
	Args   []string
	Getenv func(string) string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// OSEnv returns the OS arguments, streams, and environment lookup.
func OSEnv() *Env {
	return &Env{
		Args:   os.Args[1:],
		Getenv: os.Getenv,
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
}

// Run parses flags and calls app.Run using the environment returned by [GetEnv].
//
// It registers flags from [HasFlags] and adds -cpuprofile, -memprofile,
// -version, and -log-level. An app may define its own -version and -log-level
// flags. If ctx has no logger, Run sets one up on the environment's stderr.
//
// Run returns parsing, profiling, or app errors, or [ErrExitVersion] after
// printing the version. Flag parsing prints help and parsing errors to stderr.
// Run updates [Env.Args] after parsing succeeds, except when handling -version.
// Use [Main] for process exit and interrupt handling.
func Run(ctx context.Context, app App) error {
	name := version.CmdName()

	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	if fa, ok := app.(HasFlags); ok {
		fa.Flags(flags)
	}

	var (
		cpuProfile = flags.String("cpuprofile", "", "Write CPU profile to `file`.")
		memProfile = flags.String("memprofile", "", "Write memory profile to `file`.")
	)
	var showVersion bool
	if flags.Lookup("version") == nil {
		flags.BoolVar(&showVersion, "version", false, "Show version.")
	}

	env := GetEnv(ctx)
	// The logger is typically initialized in Main. If Run is called directly
	// (e.g., in tests), a default logger will be created if one is not present
	// in the context. The log level for this logger can be configured via flags.
	if logger.IsDefault(logger.Get(ctx)) {
		level := new(slog.LevelVar)
		level.Set(slog.LevelInfo)
		l := newLogger(env.Stderr, level)
		ctx = logger.Put(ctx, l)
	}

	// Add log-level flag if not already defined by the app.
	if flags.Lookup("log-level") == nil {
		flags.Var(logLevelFlag{
			logger.LevelVar(ctx),
		}, "log-level", "Log level (debug, info, warn, error).")
	}

	flags.Usage = usage(flags, env)
	flags.SetOutput(env.Stderr)
	if err := flags.Parse(env.Args); err != nil {
		// Already printed to stderr by flag package, so mark as an unprintable error.
		return &unprintableError{
			err,
		}
	}
	if *cpuProfile != "" {
		f, err := os.Create(*cpuProfile)
		if err != nil {
			return fmt.Errorf("could not create CPU profile: %w", err)
		}
		defer f.Close()
		if err := pprof.StartCPUProfile(f); err != nil {
			return fmt.Errorf("could not start CPU profile: %w", err)
		}
		defer pprof.StopCPUProfile()
	}

	if showVersion {
		fmt.Fprint(env.Stderr, version.Version())
		return ErrExitVersion
	}

	env.Args = flags.Args()

	if err := app.Run(WithEnv(ctx, env)); err != nil {
		return err
	}

	if *memProfile != "" {
		f, err := os.Create(*memProfile)
		if err != nil {
			return fmt.Errorf("could not create memory profile: %w", err)
		}
		defer f.Close()
		runtime.GC() // get up-to-date statistics
		if err := pprof.WriteHeapProfile(f); err != nil {
			return fmt.Errorf("could not write memory profile: %w", err)
		}
	}

	return nil
}

func newLogger(w io.Writer, level *slog.LevelVar) *logger.Logger {
	l := logger.New(level)
	opts := &tint.Options{
		Level:      l.Level,
		TimeFormat: time.Kitchen,
	}

	var handler slog.Handler
	if f, ok := w.(*os.File); ok && IsTerminal(int(f.Fd())) {
		handler = tint.NewTextHandler(w, opts)
	} else {
		handler = slog.NewJSONHandler(w, &slog.HandlerOptions{
			Level:       l.Level,
			ReplaceAttr: replaceTimeDuration,
		})
	}
	l.Attach(handler)
	return l
}

func replaceTimeDuration(groups []string, attr slog.Attr) slog.Attr {
	if attr.Value.Kind() != slog.KindDuration {
		return attr
	}
	return slog.String(attr.Key, attr.Value.Duration().String())
}

// IsTerminal reports whether the file descriptor is connected to a terminal.
// It's a variable so that it can be mocked in tests.
var IsTerminal = term.IsTerminal

func usage(flags *flag.FlagSet, env *Env) func() {
	return func() {
		var b bytes.Buffer
		if docSrc != nil {
			fmt.Fprintf(&b, "%s\n", doc.Get(parseDocComment))
		}
		fmt.Fprint(&b, "Available flags:\n\n")

		oldOutput := flags.Output()
		flags.SetOutput(&b)
		flags.PrintDefaults()
		flags.SetOutput(oldOutput)

		fmt.Fprint(&b, "\nTo disable the pager, set the NO_PAGER environment variable.\n")

		if f, ok := env.Stderr.(*os.File); ok && IsTerminal(int(f.Fd())) && env.Getenv("NO_PAGER") == "" {
			pager := env.Getenv("PAGER")
			if pager == "" {
				if path, err := exec.LookPath("less"); err == nil {
					pager = path
				} else if path, err := exec.LookPath("more"); err == nil {
					pager = path
				}
			}

			if pager != "" {
				cmd := exec.Command(pager)
				cmd.Stdin = &b
				cmd.Stdout = f
				cmd.Stderr = f
				if err := cmd.Run(); err == nil {
					return
				}
			}
		}

		b.WriteTo(env.Stderr)
	}
}

var (
	docSrc []byte
	doc    syncx.Lazy[string]
)

// SetDocComment uses the block comment in src as the command's help text.
// Call it during initialization; the text is cached on first use. The opening
// /* and closing */ must each be on a line by themselves.
//
// Embed the main package's doc.go to use its package comment as help text:
//
//	import _ "embed"
//
//	//go:embed doc.go
//	var doc []byte
//
//	func init() { cli.SetDocComment(doc) }
func SetDocComment(src []byte) { docSrc = src }

func parseDocComment() string {
	s := bufio.NewScanner(bytes.NewReader(docSrc))
	var (
		doc       strings.Builder
		inComment bool
	)
	for s.Scan() {
		line := s.Text()
		if line == "/*" {
			inComment = true
			continue
		}
		if line == "*/" {
			// Comment ended, stop scanning.
			break
		}
		if inComment {
			doc.WriteString(line)
			doc.WriteString("\n")
		}
	}
	if err := s.Err(); err != nil {
		panic(err)
	}
	return doc.String()
}
