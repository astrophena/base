// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package progressbar_test

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"go.astrophena.name/base/cli/progressbar"
	"go.astrophena.name/base/testutil"
	"go.astrophena.name/base/txtar"
)

var update = flag.Bool("update", false, "update golden files")

func TestRender(t *testing.T) {
	t.Parallel()
	testutil.RunGolden(t, "testdata/*.txtar", func(t *testing.T, path string) []byte {
		ar, err := txtar.ParseFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var result bytes.Buffer
		synctest.Test(t, func(t *testing.T) {
			for _, file := range ar.Files {
				tc := testutil.UnmarshalJSON[struct {
					Total   int
					Current int
					Width   int
					Title   string
					Failed  bool
				}](t, file.Data)
				var out bytes.Buffer
				bar := progressbar.New(&out, tc.Total, true, progressbar.WithWidth(tc.Width))
				bar.SetTitle(tc.Title)
				bar.Start()
				for range tc.Current {
					bar.Increment()
				}
				if err := bar.Stop(tc.Failed); err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(&result, "-- %s --\n%s\n", file.Name, lastFrame(out.String()))
			}
		})
		return result.Bytes()
	}, *update)
}

func TestLifecycle(t *testing.T) {
	t.Parallel()
	for name, interactive := range map[string]bool{"interactive": true, "plain": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var out bytes.Buffer
				bar := progressbar.New(&out, 1, interactive)
				bar.SetTitle("checking")
				bar.Increment()
				testutil.AssertEqual(t, out.String(), "")
				bar.Start()
				bar.Start()
				if err := bar.Stop(false); err != nil {
					t.Fatal(err)
				}
				stopped := out.String()
				if interactive {
					if !strings.HasPrefix(lastFrame(stopped), "checking |") || !strings.Contains(stopped, "1/1 [100%] in 0.0s") {
						t.Errorf("unexpected final output: %q", stopped)
					}
				} else {
					testutil.AssertEqual(t, stopped, "")
				}
				bar.Start()
				bar.SetTitle("late update")
				bar.Increment()
				if err := bar.Stop(true); err != nil {
					t.Fatal(err)
				}
				testutil.AssertEqual(t, out.String(), stopped)
				bar.Printf("processed %d files", 1)
				testutil.AssertEqual(t, out.String(), stopped+"processed 1 files\n")
			})
		})
	}
}

func TestStopBeforeStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		bar := progressbar.New(&out, 1, true)
		if err := bar.Stop(false); err != nil {
			t.Fatal(err)
		}
		bar.Start()
		bar.SetTitle("checking")
		bar.Increment()
		if err := bar.Stop(true); err != nil {
			t.Fatal(err)
		}
		testutil.AssertEqual(t, out.String(), "")
	})
}

func TestConcurrentLifecycle(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		bar := progressbar.New(&out, 400, true)
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				bar.Start()
				for range 100 {
					bar.SetTitle("checking")
					bar.Increment()
					bar.Printf("message")
					bar.Err()
				}
			})
		}
		wg.Wait()
		for range 4 {
			wg.Go(func() {
				if err := bar.Stop(false); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if !strings.Contains(lastFrame(out.String()), "400/400 [100%]") {
			t.Errorf("unexpected final frame: %q", lastFrame(out.String()))
		}
		testutil.AssertEqual(t, strings.Count(out.String(), "message\n"), 400)
	})
}

func TestConcurrentStartAndStop(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		bar := progressbar.New(&out, 1, true)
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(bar.Start)
			wg.Go(func() {
				if err := bar.Stop(false); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		stopped := out.String()
		bar.Start()
		bar.Increment()
		testutil.AssertEqual(t, out.String(), stopped)
	})
}

func TestTimer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		bar := progressbar.New(&out, 1, true)
		bar.Start()
		synctest.Wait()
		time.Sleep(250 * time.Millisecond)
		synctest.Wait()
		if !strings.Contains(out.String(), "in 0.2s") {
			t.Errorf("timer did not update: %q", out.String())
		}
		if err := bar.Stop(false); err != nil {
			t.Fatal(err)
		}
		stopped := out.String()
		time.Sleep(time.Second)
		testutil.AssertEqual(t, out.String(), stopped)
	})
}

func TestPrintf(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		bar := progressbar.New(&out, 1, true)
		bar.Printf("before")
		testutil.AssertEqual(t, out.String(), "before\n")
		bar.Start()
		bar.Printf("processed %d files", 3)
		if err := bar.Stop(false); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "\r\033[Kprocessed 3 files\n\r|") {
			t.Errorf("message did not clear and restore the bar: %q", out.String())
		}
	})
}

func TestWidths(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		for columns := 1; columns <= 120; columns++ {
			var out bytes.Buffer
			bar := progressbar.New(&out, 1, true, progressbar.WithWidth(columns))
			bar.SetTitle(strings.Repeat("long command ", 20))
			bar.Start()
			bar.Increment()
			bar.Increment()
			if err := bar.Stop(false); err != nil {
				t.Fatal(err)
			}
			for _, frame := range strings.Split(out.String(), "\r")[1:] {
				line := strings.TrimSuffix(strings.TrimSuffix(frame, "\n"), "\033[K")
				if n := utf8.RuneCountInString(line); n >= columns {
					t.Errorf("width %d: frame uses %d columns: %q", columns, n, line)
				}
			}
		}
	})
}

type failingWriter struct {
	calls  int
	failAt int
	err    error
}

func (w *failingWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls >= w.failAt {
		return len(p) - 1, w.err
	}
	return len(p), nil
}

func TestOutputErrors(t *testing.T) {
	t.Parallel()
	errWrite := errors.New("write failed")
	cases := map[string]struct {
		failAt int
		err    error
		want   error
	}{
		"initial render": {failAt: 1, err: errWrite, want: errWrite},
		"title":          {failAt: 2, err: errWrite, want: errWrite},
		"final render":   {failAt: 3, err: errWrite, want: errWrite},
		"short write":    {failAt: 1, want: io.ErrShortWrite},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				w := &failingWriter{failAt: tc.failAt, err: tc.err}
				bar := progressbar.New(w, 1, true)
				bar.Start()
				bar.SetTitle("checking")
				if err := bar.Stop(false); !errors.Is(err, tc.want) {
					t.Errorf("Stop error = %v; want %v", err, tc.want)
				}
				bar.Printf("suppressed")
				testutil.AssertEqual(t, w.calls, tc.failAt)
				testutil.AssertEqual(t, bar.Err(), tc.want)
				if err := bar.Stop(true); !errors.Is(err, tc.want) {
					t.Errorf("second Stop error = %v; want %v", err, tc.want)
				}
			})
		})
	}
}

func TestPrintfOutputError(t *testing.T) {
	t.Parallel()
	errWrite := errors.New("message write failed")
	w := &failingWriter{failAt: 1, err: errWrite}
	bar := progressbar.New(w, 1, false)
	bar.Start()
	bar.Printf("message")
	bar.Printf("suppressed")
	testutil.AssertEqual(t, bar.Err(), errWrite)
	testutil.AssertEqual(t, bar.Stop(false), errWrite)
	testutil.AssertEqual(t, w.calls, 1)
}

func TestTimerOutputError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		errWrite := errors.New("timer write failed")
		w := &failingWriter{failAt: 2, err: errWrite}
		bar := progressbar.New(w, 1, true)
		bar.Start()
		synctest.Wait()
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		testutil.AssertEqual(t, bar.Err(), errWrite)
		testutil.AssertEqual(t, bar.Stop(false), errWrite)
		testutil.AssertEqual(t, w.calls, 2)
	})
}

func TestElapsedTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		bar := progressbar.New(&out, 0, true)
		bar.Start()
		synctest.Wait()
		time.Sleep(65 * time.Second)
		if err := bar.Stop(false); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(lastFrame(out.String()), "in 1m5s") {
			t.Errorf("unexpected elapsed time: %q", lastFrame(out.String()))
		}
	})
}

func TestInvalidConfiguration(t *testing.T) {
	t.Parallel()
	cases := map[string]func(){
		"negative total": func() { progressbar.New(io.Discard, -1, true) },
		"nil writer":     func() { progressbar.New(nil, 1, true) },
		"zero width":     func() { progressbar.WithWidth(0) },
		"negative width": func() { progressbar.WithWidth(-1) },
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Error("invalid configuration did not panic")
				}
			}()
			f()
		})
	}
}

func lastFrame(output string) string {
	_, frame, _ := strings.CutLast(output, "\r")
	return strings.TrimSuffix(strings.TrimSuffix(frame, "\n"), "\033[K")
}

func ExampleNew() {
	bar := progressbar.New(os.Stdout, 2, false)
	bar.Start()
	bar.SetTitle("installing")
	bar.Increment()
	bar.Printf("processed %d packages", 1)
	bar.Increment()
	if err := bar.Stop(false); err != nil {
		fmt.Println(err)
	}

	// Output:
	// processed 1 packages
}

func ExampleBar_Printf() {
	bar := progressbar.New(os.Stdout, 1, false)
	bar.Printf("processed %s", "tools")

	// Output:
	// processed tools
}
