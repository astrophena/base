// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package metrics

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestCollectorFreshness(t *testing.T) {
	var (
		r       Registry
		g       = MustGauge("temperature", "Temperature.", "room")
		c       = MustCounter("reads_total", "Reads.")
		other   = MustGauge("other", "Other.")
		label   = "living"
		mode    string
		failure = errors.New("sensor failed")
	)

	if err := r.RegisterCollector([]Metric{g, c}, func(ctx context.Context, rec *Recorder) error {
		if err := ctx.Err(); err != nil {
			return err
		}

		switch mode {
		case "omit":
			return nil
		case "nil":
			rec.Gauge(nil, 1)
		case "unknown":
			rec.Gauge(other, 1)
		case "labels":
			rec.Gauge(g, 1)
		case "nan":
			rec.Gauge(g, math.NaN(), label)
		case "inf":
			rec.Gauge(g, math.Inf(1), label)
		case "negative":
			rec.Counter(c, -1)
		default:
			rec.Gauge(g, 21, label)
		}

		if mode == "duplicate" {
			rec.Gauge(g, 22, label)
		}

		if mode == "failure" {
			return failure
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	for _, step := range []string{
		"ok",
		"duplicate",
		"ok",
		"failure",
		"ok",
		"nil",
		"unknown",
		"labels",
		"nan",
		"inf",
		"negative",
		"cancel",
		"omit",
		"ok",
	} {
		mode = step
		ctx := context.Background()
		if mode == "cancel" {
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			cancel()
		}

		var buf bytes.Buffer
		err := r.Write(ctx, &buf)

		switch mode {
		case "ok":
			if err != nil || !strings.Contains(buf.String(), `temperature{room="living"} 21`+"\n") {
				t.Fatalf("recovery: %v, %q", err, &buf)
			}
		case "omit":
			if err != nil || strings.Contains(buf.String(), "room=") {
				t.Fatalf("omitted metric remains: %v, %q", err, &buf)
			}
		default:
			if err == nil || buf.Len() != 0 {
				t.Fatalf("%s: error %v, output %q", mode, err, &buf)
			}

			if mode == "failure" {
				if !errors.Is(err, failure) {
					t.Fatalf("collector error not preserved: %v", err)
				}

				rec := httptest.NewRecorder()
				r.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
				if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "temperature") {
					t.Fatalf("failed HTTP scrape: %d, %q", rec.Code, rec.Body.String())
				}
			}
		}
	}

	for _, room := range []string{"living", "kitchen", "outside"} {
		label = room
		if err := r.Write(context.Background(), io.Discard); err != nil {
			t.Fatal(err)
		}

		if got := len(r.cache.recorder.values[&g.d].series); got != 1 {
			t.Fatalf("retained %d label sets", got)
		}
	}
}

func TestScrapeAllocations(t *testing.T) {
	r := benchmarkRegistry(t, 20)
	g := MustGauge("temperature", "Temperature.", "room")
	if err := r.RegisterCollector([]Metric{g}, func(_ context.Context, rec *Recorder) error {
		rec.Gauge(g, 21, "living")
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	measure := func() {
		if err := r.Write(context.Background(), io.Discard); err != nil {
			panic(err)
		}
	}

	if n := testing.AllocsPerRun(100, measure); n != 0 {
		t.Fatalf("warm scrape: %g allocations", n)
	}

	cached := r.cache
	runtime.GC()
	runtime.GC()

	if r.cache != cached {
		t.Fatal("workspace lost across GC")
	}

	if n := testing.AllocsPerRun(100, measure); n != 0 {
		t.Fatalf("scrape after GC: %g allocations", n)
	}

	t.Logf("retained capacities: output=%d bytes, samples=%d, counts=%d, collectors=%d", cap(cached.output), cap(cached.samples), cap(cached.counts), cap(cached.collectors))
}

type delayedWriter struct {
	entered chan struct{}
	resume  chan struct{}
	data    []byte
}

func (w *delayedWriter) Write(p []byte) (int, error) {
	close(w.entered)
	<-w.resume
	w.data = bytes.Clone(p)
	return len(p), nil
}

func TestOverlappingScrapes(t *testing.T) {
	var (
		r   Registry
		c   = MustCounter("jobs_total", "Jobs.")
		ctx = context.Background()
	)

	if err := r.Register(c); err != nil {
		t.Fatal(err)
	}

	w := Get(Put(ctx, &r))
	w.Add(c, 1)
	first := &delayedWriter{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	done := make(chan error, 1)
	go func() { done <- r.Write(ctx, first) }()
	<-first.entered

	// A slow destination must neither hold the registry lock nor lend its buffer.
	w.Add(c, 1)
	var second bytes.Buffer
	if err := r.Write(ctx, &second); err != nil {
		t.Fatal(err)
	}
	close(first.resume)

	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if !bytes.HasSuffix(first.data, []byte("jobs_total 1\n")) || !strings.HasSuffix(second.String(), "jobs_total 2\n") {
		t.Fatalf("overlapping output corrupted: %q, %q", first.data, &second)
	}
}

func TestConcurrentScrapesAndRecording(t *testing.T) {
	var (
		r   Registry
		c   = MustCounter("jobs_total", "Jobs.", "result")
		h   = MustHistogram("duration", "Duration.", []float64{1, 2}, "result")
		g   = MustGauge("temperature", "Temperature.")
		ctx = context.Background()
		wg  sync.WaitGroup
	)

	if err := r.Register(c, h); err != nil {
		t.Fatal(err)
	}

	w := Get(Put(ctx, &r))
	if err := r.RegisterCollector([]Metric{g}, func(_ context.Context, rec *Recorder) error {
		// Collection runs outside the registry lock.
		w.Add(c, 1, "ok")
		rec.Gauge(g, 21)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	for range 8 {
		wg.Go(func() {
			for range 30 {
				w.Observe(h, .5, "ok")
				if err := r.Write(ctx, io.Discard); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()

	var buf bytes.Buffer
	if err := r.Write(ctx, &buf); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(buf.String(), "jobs_total{result=\"ok\"} 240\n") || !strings.Contains(buf.String(), "duration_count{result=\"ok\"} 240\n") {
		t.Fatalf("lost recordings: %s", &buf)
	}
}

type failedWriter struct {
	err error
}

func (w failedWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriterFailureAndGrowth(t *testing.T) {
	var (
		r       Registry
		ctx     = context.Background()
		g       = MustGauge("temperature", "Temperature.", "room")
		failure = errors.New("destination failed")
	)

	if err := r.RegisterCollector([]Metric{g}, func(_ context.Context, rec *Recorder) error {
		rec.Gauge(g, 3, "b")
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	w := Get(Put(ctx, &r))
	w.Set(g, 1, "z")
	if err := r.Write(ctx, failedWriter{
		failure,
	}); !errors.Is(err, failure) {
		t.Fatalf("writer error = %v", err)
	}
	w.Set(g, 2, "a")

	c := MustCounter("count", "Count.")
	if err := r.Register(c); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := r.Write(ctx, &buf); err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(buf.String(), "# HELP count ") || !strings.HasSuffix(buf.String(), "temperature{room=\"a\"} 2\ntemperature{room=\"b\"} 3\ntemperature{room=\"z\"} 1\n") {
		t.Fatalf("growth changed ordering: %s", &buf)
	}
}

func TestWorkspaceBounds(t *testing.T) {
	for _, mode := range []string{"output", "series", "collector"} {
		t.Run(mode, func(t *testing.T) {
			var r Registry
			g := MustGauge("value", "Value.", "label")
			if mode == "collector" {
				if err := r.RegisterCollector([]Metric{g}, func(_ context.Context, rec *Recorder) error {
					rec.Gauge(g, 1, strings.Repeat("x", 50<<10))
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := r.Register(g); err != nil {
					t.Fatal(err)
				}

				w := Get(Put(context.Background(), &r))
				if mode == "output" {
					w.Set(g, 1, strings.Repeat("x", 300<<10))
				} else {
					for i := range 1040 {
						w.Set(g, 1, fmt.Sprint(i))
					}
				}
			}

			if err := r.Write(context.Background(), io.Discard); err != nil {
				t.Fatal(err)
			}

			if r.cache != nil {
				t.Fatal("oversized workspace retained")
			}
		})
	}
}

func TestLabelKeysAndControlBytes(t *testing.T) {
	var r Registry
	g := MustGauge("value", "Value.", "a", "b")
	if err := r.Register(g); err != nil {
		t.Fatal(err)
	}

	w := Get(Put(context.Background(), &r))
	w.Set(g, 1, "ab", "c")
	w.Set(g, 2, "a", "bc")
	w.Set(g, 3, strings.Repeat("x", 300), "")
	w.Set(g, 4, "\t\r\x00", "")
	var buf bytes.Buffer
	if err := r.Write(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}

	for _, sample := range []string{
		"value{a=\"ab\",b=\"c\"} 1\n",
		"value{a=\"a\",b=\"bc\"} 2\n",
		"value{a=\"" + strings.Repeat("x", 300) + "\",b=\"\"} 3\n",
		"value{a=\"\t\r\x00\",b=\"\"} 4\n",
	} {
		if !strings.Contains(buf.String(), sample) {
			t.Fatalf("missing %q", sample)
		}
	}
}
