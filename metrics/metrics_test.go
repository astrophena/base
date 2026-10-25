// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package metrics

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDefinitionsAndRegistration(t *testing.T) {
	for _, name := range []string{"", "1bad", "bad-name"} {
		if _, err := NewCounter(name, "help"); err == nil {
			t.Errorf("NewCounter(%q) succeeded", name)
		}
	}

	if _, err := NewGauge("valid", "help", "bad:label"); err == nil {
		t.Fatal("accepted invalid label name")
	}

	if _, err := NewHistogram("valid", "help", []float64{1, 1}); err == nil {
		t.Fatal("accepted duplicate buckets")
	}

	r := new(Registry)
	h := MustHistogram("duration", "help", []float64{1})
	if err := r.Register(h); err != nil {
		t.Fatal(err)
	}

	if err := r.Register(MustGauge("duration_sum", "help")); err == nil {
		t.Fatal("accepted histogram sample collision")
	}

	if err := r.Register((*Counter)(nil)); err == nil {
		t.Fatal("accepted typed nil definition")
	}

	if err := r.Register(MustCounter("other", "help"), MustGauge("duration", "help")); err == nil {
		t.Fatal("accepted duplicate in batch")
	}

	if _, ok := r.families["other"]; ok {
		t.Fatal("failed registration changed registry")
	}
}

func TestHandler(t *testing.T) {
	var (
		r   Registry
		g   = MustGauge("queue_size", "Queue size")
		ctx = context.Background()
	)

	if err := r.Register(g); err != nil {
		t.Fatal(err)
	}
	Get(Put(ctx, &r)).Set(g, 3)

	var buf bytes.Buffer
	if err := r.Write(ctx, &buf); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	r.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != buf.String() {
		t.Fatalf("handler differs from Write: status %d, body %q", rec.Code, rec.Body.String())
	}

	if got := rec.Header().Get("Content-Type"); got != "text/plain; version=0.0.4; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}

	rec = httptest.NewRecorder()
	r.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/metrics", nil))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("POST status %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestNoopWriter(t *testing.T) {
	c := MustCounter("work_total", "Work")
	Get(context.Background()).Add(c, 1)

	var w Writer
	w.Add(c, 1)
}
