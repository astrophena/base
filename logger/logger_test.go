// © 2024 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package logger

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"go.astrophena.name/base/testutil"
)

func TestLogger(t *testing.T) {
	level := new(slog.LevelVar)
	level.Set(slog.LevelDebug)
	l := New(level)

	var buf bytes.Buffer
	h := slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		Level: l.Level,
	})
	l.Attach(h)

	ctx := context.Background()

	t.Run("default logger", func(t *testing.T) {
		// This will use the default logger, which discards everything.
		// We check that it doesn't panic and that the buffer is empty.
		buf.Reset()
		Info(ctx, "hello")
		testutil.AssertEqual(t, buf.Len(), 0)
		testutil.AssertEqual(t, IsDefault(Get(ctx)), true)
	})

	ctx = Put(ctx, l)
	testutil.AssertEqual(t, IsDefault(Get(ctx)), false)

	t.Run("get", func(t *testing.T) {
		got := Get(ctx)
		testutil.AssertEqual(t, got, l)
	})

	t.Run("level var", func(t *testing.T) {
		got := LevelVar(ctx)
		testutil.AssertEqual(t, got, l.Level)

		buf.Reset()
		Debug(ctx, "should be logged")
		if buf.Len() == 0 {
			t.Fatal("expected log message, but buffer is empty")
		}

		got.Set(slog.LevelInfo)
		buf.Reset()
		Debug(ctx, "should not be logged")
		if buf.Len() != 0 {
			t.Fatalf("expected empty buffer, but got: %s", buf.String())
		}

		Info(ctx, "should be logged")
		if buf.Len() == 0 {
			t.Fatal("expected log message for info, but buffer is empty")
		}

		// Reset for other tests.
		got.Set(slog.LevelDebug)
	})

	t.Run("attach and detach", func(t *testing.T) {
		var buf1, buf2 bytes.Buffer

		h1 := slog.NewJSONHandler(&buf1, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		})
		h2 := slog.NewTextHandler(&buf2, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		})

		logger := New(nil)
		logger.Attach(h1)
		logger.Attach(h2)

		ctx := Put(context.Background(), logger)

		Debug(ctx, "debug msg")
		Info(ctx, "info msg")

		if !strings.Contains(buf1.String(), `"msg":"debug msg"`) {
			t.Error("h1 should contain debug msg")
		}
		if !strings.Contains(buf1.String(), `"msg":"info msg"`) {
			t.Error("h1 should contain info msg")
		}
		if strings.Contains(buf2.String(), "level=DEBUG") {
			t.Error("h2 should not contain debug msg")
		}
		if !strings.Contains(buf2.String(), "level=INFO") {
			t.Error("h2 should contain info msg")
		}

		// Detach h2 and log again.
		logger.Detach(h2)
		buf1.Reset()
		buf2.Reset()

		Debug(ctx, "debug again")
		Info(ctx, "info again")

		if !strings.Contains(buf1.String(), "debug again") {
			t.Error("h1 should contain the second debug message")
		}
		if !strings.Contains(buf1.String(), "info again") {
			t.Error("h1 should contain the second info message")
		}
		if buf2.Len() > 0 {
			t.Errorf("h2's buffer should be empty, but got: %s", buf2.String())
		}
	})

	t.Run("info", func(t *testing.T) {
		buf.Reset()
		Info(ctx, "info message", slog.String("key", "value"))
		if !strings.Contains(buf.String(), `"level":"INFO"`) {
			t.Errorf("log output should contain INFO level")
		}
		if !strings.Contains(buf.String(), `"msg":"info message"`) {
			t.Errorf("log output should contain correct message")
		}
		if !strings.Contains(buf.String(), `"key":"value"`) {
			t.Errorf("log output should contain correct attributes")
		}
	})

	t.Run("debug", func(t *testing.T) {
		buf.Reset()
		Debug(ctx, "debug message", slog.Bool("ok", true))
		if !strings.Contains(buf.String(), `"level":"DEBUG"`) {
			t.Errorf("log output should contain DEBUG level")
		}
		if !strings.Contains(buf.String(), `"msg":"debug message"`) {
			t.Errorf("log output should contain correct message")
		}
		if !strings.Contains(buf.String(), `"ok":true`) {
			t.Errorf("log output should contain correct attributes")
		}
	})

	t.Run("warb", func(t *testing.T) {
		buf.Reset()
		Warn(ctx, "warn message", slog.Int("code", 123))
		if !strings.Contains(buf.String(), `"level":"WARN"`) {
			t.Errorf("log output should contain WARN level")
		}
		if !strings.Contains(buf.String(), `"msg":"warn message"`) {
			t.Errorf("log output should contain correct message")
		}
		if !strings.Contains(buf.String(), `"code":123`) {
			t.Errorf("log output should contain correct attributes")
		}
	})

	t.Run("error", func(t *testing.T) {
		buf.Reset()
		Error(ctx, "error message", slog.Any("err", "some error"))
		if !strings.Contains(buf.String(), `"level":"ERROR"`) {
			t.Errorf("log output should contain ERROR level")
		}
		if !strings.Contains(buf.String(), `"msg":"error message"`) {
			t.Errorf("log output should contain correct message")
		}
		if !strings.Contains(buf.String(), `"err":"some error"`) {
			t.Errorf("log output should contain correct attributes")
		}
	})
}
