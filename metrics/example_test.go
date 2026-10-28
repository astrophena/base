// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package metrics_test

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"

	"go.astrophena.name/base/metrics"
)

func Example() {
	var registry metrics.Registry
	requests := metrics.MustCounter("requests_total", "Requests handled.", "path")
	if err := registry.Register(requests); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) {
		ctx := metrics.Put(r.Context(), &registry)
		metrics.Get(ctx).Add(requests, 1, "/hello")
		fmt.Fprintln(w, "hello")
	})
	mux.Handle("GET /metrics", registry.Handler())

	if err := http.ListenAndServe("localhost:3000", mux); err != nil {
		log.Fatal(err)
	}
}

func ExampleRegistry_RegisterCollector() {
	var registry metrics.Registry
	heap := metrics.MustGauge("heap_alloc_bytes", "Allocated heap memory.")

	if err := registry.RegisterCollector([]metrics.Metric{heap},
		func(_ context.Context, rec *metrics.Recorder) error {
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			rec.Gauge(heap, float64(stats.HeapAlloc))
			return nil
		}); err != nil {
		log.Fatal(err)
	}

	if err := registry.Write(context.Background(), os.Stdout); err != nil {
		log.Fatal(err)
	}
}
