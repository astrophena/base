// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package metrics

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
)

func benchmarkRegistry(b testing.TB, routes int) *Registry {
	b.Helper()

	var (
		r        = new(Registry)
		labels   = []string{"endpoint", "method", "route", "status"}
		requests = MustCounter("http_server_requests_total", "HTTP requests completed.", labels...)
		duration = MustHistogram("http_server_request_duration_seconds", "Request duration.", []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10}, labels...)
		size     = MustHistogram("http_server_response_size_bytes", "Response size.", []float64{1024, 4096, 16384, 65536, 262144, 1048576, 4194304}, labels...)
	)

	if err := r.Register(requests, duration, size); err != nil {
		b.Fatal(err)
	}

	w := Get(Put(context.Background(), r))
	for i := range routes {
		route := fmt.Sprintf("GET /channels/%d/messages", i)
		w.Add(requests, 100, "admin", "GET", route, "200")
		w.Observe(duration, .125, "admin", "GET", route, "200")
		w.Observe(size, 8192, "admin", "GET", route, "200")
	}

	for i := range 26 {
		g := MustGauge(fmt.Sprintf("overseer_state_%d", i), "Current state.")
		if err := r.RegisterCollector([]Metric{g}, func(_ context.Context, rec *Recorder) error {
			rec.Gauge(g, 42)
			return nil
		}); err != nil {
			b.Fatal(err)
		}
	}

	return r
}

func BenchmarkExport(b *testing.B) {
	for _, routes := range []int{20, 200, 2000} {
		b.Run(fmt.Sprintf("Routes%d", routes), func(b *testing.B) {
			r := benchmarkRegistry(b, routes)
			ctx := context.Background()
			if err := r.Write(ctx, io.Discard); err != nil {
				b.Fatal(err)
			}

			b.ReportAllocs()

			for b.Loop() {
				if err := r.Write(ctx, io.Discard); err != nil {
					b.Fatal(err)
				}
			}
		})
	}

	b.Run("AfterGC", func(b *testing.B) {
		r := benchmarkRegistry(b, 20)
		ctx := context.Background()
		if err := r.Write(ctx, io.Discard); err != nil {
			b.Fatal(err)
		}

		b.ReportAllocs()

		for b.Loop() {
			b.StopTimer()
			runtime.GC()
			runtime.GC()
			b.StartTimer()

			if err := r.Write(ctx, io.Discard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Parallel", func(b *testing.B) {
		r := benchmarkRegistry(b, 20)
		ctx := context.Background()
		b.ReportAllocs()
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				if err := r.Write(ctx, io.Discard); err != nil {
					b.Error(err)
				}
			}
		})
	})
	b.Run("Cold", func(b *testing.B) {
		ctx := context.Background()
		b.ReportAllocs()

		for b.Loop() {
			b.StopTimer()
			r := benchmarkRegistry(b, 20)
			b.StartTimer()

			if err := r.Write(ctx, io.Discard); err != nil {
				b.Fatal(err)
			}
		}
	})
}

type benchmarkResponse struct {
	header http.Header
}

func (w *benchmarkResponse) Header() http.Header       { return w.header }
func (*benchmarkResponse) WriteHeader(int)             {}
func (*benchmarkResponse) Write(p []byte) (int, error) { return len(p), nil }

func BenchmarkHandler(b *testing.B) {
	r := benchmarkRegistry(b, 20)
	h := r.Handler()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	w := &benchmarkResponse{
		header: make(http.Header),
	}
	h.ServeHTTP(w, req)
	b.ReportAllocs()

	for b.Loop() {
		h.ServeHTTP(w, req)
	}
}

func BenchmarkRecording(b *testing.B) {
	for _, labels := range [][]string{nil, {"admin", "GET", "/channels/{channel}/messages", "200"}} {
		b.Run(fmt.Sprintf("Labels%d", len(labels)), func(b *testing.B) {
			r := new(Registry)
			c := MustCounter("requests_total", "Requests.", []string{"endpoint", "method", "route", "status"}[:len(labels)]...)
			if err := r.Register(c); err != nil {
				b.Fatal(err)
			}

			w := Get(Put(context.Background(), r))
			w.Add(c, 1, labels...)
			b.ReportAllocs()

			for b.Loop() {
				w.Add(c, 1, labels...)
			}
		})
	}
}

func BenchmarkCollector(b *testing.B) {
	for _, changing := range []bool{false, true} {
		b.Run(fmt.Sprintf("Changing%t", changing), func(b *testing.B) {
			r := new(Registry)
			g := MustGauge("temperature", "Temperature.", "room")
			label := "living"
			if err := r.RegisterCollector([]Metric{g}, func(_ context.Context, rec *Recorder) error {
				rec.Gauge(g, 21, label)
				return nil
			}); err != nil {
				b.Fatal(err)
			}

			ctx := context.Background()
			if err := r.Write(ctx, io.Discard); err != nil {
				b.Fatal(err)
			}

			b.ReportAllocs()

			for b.Loop() {
				if changing {
					if label == "living" {
						label = "kitchen"
					} else {
						label = "living"
					}
				}

				if err := r.Write(ctx, io.Discard); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkNewSeries(b *testing.B) {
	ctx := context.Background()
	c := MustCounter("requests_total", "Requests.", "endpoint", "method", "route", "status")
	b.ReportAllocs()

	for b.Loop() {
		b.StopTimer()
		r := new(Registry)
		if err := r.Register(c); err != nil {
			b.Fatal(err)
		}

		w := Get(Put(ctx, r))
		b.StartTimer()

		w.Add(c, 1, "admin", "GET", "/channels/{channel}/messages", "200")
	}
}
