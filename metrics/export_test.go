// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package metrics

import (
	"bytes"
	"context"
	"flag"
	"math"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "update golden files")

func TestExportGolden(t *testing.T) {
	var (
		r         Registry
		ctx       = context.Background()
		c         = MustCounter("jobs_total", "Jobs\\done\nnow", "kind", "target")
		g         = MustGauge("value", "Values.", "kind")
		h         = MustHistogram("duration", "Duration.", []float64{-1, 0, .005, 1e20}, "kind")
		empty     = MustHistogram("empty", "No labels.", []float64{1})
		collected = MustGauge("collected", "Collected.", "room")
	)

	if err := r.Register(h, g, c, empty); err != nil {
		t.Fatal(err)
	}

	w := Get(Put(ctx, &r))
	w.Add(c, 2, "z", "")
	w.Add(c, 3, "a\"b\\c\nd", "кириллица")

	w.Set(g, math.Copysign(0, -1), "negative_zero")
	w.Set(g, 1e-20, "tiny")
	w.Set(g, 1e20, "huge")
	w.Set(g, -math.MaxFloat64, "max")

	w.Observe(h, -2, "a")
	w.Observe(h, .005, "a")
	w.Observe(h, 1e30, "a")
	w.Observe(h, 0, "z")

	// Preserve the existing float formatting even when counts exceed 2^53.
	r.families["empty"].series[""].count = 1<<53 + 1
	r.families["empty"].series[""].counts[0] = 1<<53 + 1
	if err := r.RegisterCollector([]Metric{collected}, func(_ context.Context, rec *Recorder) error {
		rec.Gauge(collected, 21, "z")
		rec.Gauge(collected, 19, "a")
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := r.Write(ctx, &buf); err != nil {
		t.Fatal(err)
	}

	path := "testdata/export.golden"
	if *update {
		if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("export differs:\n%s\nwant:\n%s", &buf, want)
	}
}
