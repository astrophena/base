// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package metrics

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

type snapshot struct {
	d      *descriptor
	series []series
}

// workspace holds a scrape until its output is written.
// A registry caches a bounded workspace between scrapes.
type workspace struct {
	output     []byte
	snapshots  []snapshot
	samples    []series
	counts     []uint64
	collectors []collector
	recorder   Recorder
}

// Write writes a Prometheus text snapshot. If a collector fails, nothing is
// written. If w fails, it may contain part of a snapshot.
func (r *Registry) Write(ctx context.Context, w io.Writer) error {
	s := r.acquire()
	defer r.release(s)

	if err := r.gather(ctx, s); err != nil {
		return err
	}

	_, err := w.Write(s.output)
	return err
}

// Handler serves snapshots on GET. A failed scrape returns HTTP 503.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s := r.acquire()
		defer r.release(s)

		if err := r.gather(req.Context(), s); err != nil {
			http.Error(w, "metrics collection failed", http.StatusServiceUnavailable)
			return
		}

		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Write(s.output)
	})
}

func (r *Registry) acquire() *workspace {
	r.cacheMu.Lock()
	s := r.cache
	r.cache = nil
	r.cacheMu.Unlock()

	if s == nil {
		s = &workspace{
			recorder: Recorder{
				values: make(map[*descriptor]*family),
			},
		}
	}

	return s
}

func (r *Registry) release(s *workspace) {
	// Check before pruning so transient cardinality cannot grow retained maps.
	keep := cap(s.output) <= 256<<10 &&
		cap(s.snapshots) <= 256 &&
		cap(s.samples) <= 1024 &&
		cap(s.counts) <= 8192 &&
		cap(s.collectors) <= 256 &&
		len(s.recorder.values) <= 256

	var series, labels, size int
	for d, f := range s.recorder.values {
		series += cap(f.ordered)
		n := 0
		for _, item := range f.ordered {
			labels += cap(item.labels)
			size += len(item.key) + len(item.text)
			for _, label := range item.labels {
				size += len(label)
			}
			if !item.seen {
				delete(f.series, item.key)
				continue
			}
			item.seen = false
			f.ordered[n] = item
			n++
		}
		clear(f.ordered[n:])
		f.ordered = f.ordered[:n]
		if n == 0 {
			delete(s.recorder.values, d)
		}
	}

	keep = keep && series <= 1024 && labels <= 2048 && size <= 128<<10

	clear(s.snapshots)
	clear(s.samples)
	clear(s.collectors)
	s.output = s.output[:0]
	s.snapshots = s.snapshots[:0]
	s.samples = s.samples[:0]
	s.counts = s.counts[:0]
	s.collectors = s.collectors[:0]
	s.recorder.defs = nil
	s.recorder.err = nil

	if keep {
		r.cacheMu.Lock()
		if r.cache == nil {
			r.cache = s
		}
		r.cacheMu.Unlock()
	}
}

func (r *Registry) snapshot(s *workspace) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var samples, counts int
	for _, f := range r.ordered {
		samples += len(f.ordered)
		counts += len(f.ordered) * len(f.d.buckets)
	}
	s.samples = slices.Grow(s.samples, samples)
	s.counts = slices.Grow(s.counts, counts)
	for _, f := range r.ordered {
		start := len(s.samples)
		for _, item := range f.ordered {
			v := *item
			i := len(s.counts)
			s.counts = append(s.counts, v.counts...)
			v.counts = s.counts[i:]
			s.samples = append(s.samples, v)
		}
		s.snapshots = append(s.snapshots, snapshot{
			d:      f.d,
			series: s.samples[start:],
		})
	}

	s.collectors = append(s.collectors, r.collectors...)
}

func (r *Registry) gather(ctx context.Context, s *workspace) error {
	r.snapshot(s)

	rec := &s.recorder
	for _, c := range s.collectors {
		rec.defs = c.defs
		if err := c.collect(ctx, rec); err != nil {
			return fmt.Errorf("metrics: collect: %w", err)
		}
		if rec.err != nil {
			return rec.err
		}
	}

	size := 0
	for i := range s.snapshots {
		f := &s.snapshots[i]
		if values := rec.values[f.d]; values != nil {
			start := len(s.samples)
			s.samples = append(s.samples, f.series...)
			for _, item := range values.ordered {
				if item.seen {
					s.samples = append(s.samples, *item)
				}
			}
			if len(f.series) > 0 {
				slices.SortFunc(s.samples[start:], func(a, b series) int {
					return slices.Compare(a.labels, b.labels)
				})
			}
			f.series = s.samples[start:]
		}
		if cap(s.output) == 0 {
			base, lines := f.d.sampleSize()
			size += len(f.d.header) + len(f.series)*base
			for _, item := range f.series {
				size += lines * len(item.text)
			}
		}
	}

	if cap(s.output) == 0 {
		s.output = make([]byte, 0, size)
	}

	for _, f := range s.snapshots {
		s.output = append(s.output, f.d.header...)
		for i := range f.series {
			s.output = appendSeries(s.output, f.d, &f.series[i])
		}
	}

	return nil
}

func appendSeries(buf []byte, d *descriptor, s *series) []byte {
	if d.kind != histogramKind {
		return appendSample(buf, d.name, s.text, s.value, "")
	}

	var cumulative uint64
	for i, count := range s.counts {
		cumulative += count
		buf = appendSample(buf, d.bucketName, s.text, float64(cumulative), d.bucketLabels[i])
	}
	buf = appendSample(buf, d.bucketName, s.text, float64(s.count), "+Inf")
	buf = appendSample(buf, d.sumName, s.text, s.value, "")
	return appendSample(buf, d.countName, s.text, float64(s.count), "")
}

func appendSample(buf []byte, name, labels string, value float64, boundary string) []byte {
	buf = append(buf, name...)
	if labels != "" || boundary != "" {
		buf = append(buf, '{')
		buf = append(buf, labels...)
		if boundary != "" {
			if labels != "" {
				buf = append(buf, ',')
			}
			buf = append(buf, "le=\""...)
			buf = append(buf, boundary...)
			buf = append(buf, '"')
		}
		buf = append(buf, '}')
	}

	buf = append(buf, ' ')
	buf = strconv.AppendFloat(buf, value, 'g', -1, 64)
	return append(buf, '\n')
}

// sampleSize bounds the bytes per series without label text and counts its samples.
func (d *descriptor) sampleSize() (int, int) {
	// A finite float64 needs at most 24 bytes in 'g' format, plus space and newline.
	const number = 26

	lines := 1
	size := len(d.name) + number
	if d.kind == histogramKind {
		lines = len(d.buckets) + 3
		size = (lines-2)*(len(d.bucketName)+number+len(`{le=""}`)) +
			len(d.sumName) + len(d.countName) + 2*number + len("+Inf")
		for _, boundary := range d.bucketLabels {
			size += len(boundary)
		}
	}

	if len(d.labels) > 0 {
		size += 2
		if d.kind == histogramKind {
			size += lines
		}
	}

	return size, lines
}

func writeEscaped(buf *strings.Builder, s string, quote bool) {
	chars := "\\\n"
	if quote {
		chars = "\\\n\""
	}

	for {
		i := strings.IndexAny(s, chars)
		if i < 0 {
			buf.WriteString(s)
			return
		}

		buf.WriteString(s[:i])
		buf.WriteByte('\\')
		if s[i] == '\n' {
			buf.WriteByte('n')
		} else {
			buf.WriteByte(s[i])
		}
		s = s[i+1:]
	}
}
