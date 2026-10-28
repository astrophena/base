// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

// Package progressbar implements a simple, non-animated progress bar with
// elapsed-time updates, inspired by [alive-progress]. Non-interactive bars emit
// only messages written with [Bar.Printf].
//
// [alive-progress]: https://github.com/rsalmei/alive-progress
package progressbar

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/term"
	"golang.org/x/text/width"
)

// Bar displays progress for a fixed number of operations. Create one with [New]
// and call [Bar.Stop] to release its background timer. Its methods are safe for
// concurrent use. A Bar must not be copied after first use. While it is active,
// other output to its writer should go through [Bar.Printf].
type Bar struct {
	mu          sync.Mutex
	w           io.Writer
	total       int
	current     int
	title       string
	startTime   time.Time
	columns     int
	started     bool
	stopped     bool
	failed      bool
	aborted     bool
	interactive bool
	err         error
	stopMonitor chan struct{}
	monitorDone chan struct{}
}

// Option configures a [Bar].
type Option func(*Bar)

// WithWidth sets the terminal width in columns. It panics if columns is not
// positive. By default, a bar reads the terminal size on each render, falling
// back to 80 columns for other writers. Rendering leaves the last column unused
// to avoid line wrapping.
func WithWidth(columns int) Option {
	if columns <= 0 {
		panic("progressbar: non-positive width")
	}
	return func(b *Bar) { b.columns = columns }
}

// New creates a [Bar] that writes to w. It panics if w is nil or total is negative.
// A zero total represents completed work. Set interactive when w is a terminal.
// If interactive is false, only [Bar.Printf] writes output; no timer goroutine is
// started.
func New(w io.Writer, total int, interactive bool, opts ...Option) *Bar {
	if w == nil {
		panic("progressbar: nil writer")
	}
	if total < 0 {
		panic("progressbar: negative total")
	}
	b := &Bar{w: w, total: total, interactive: interactive}
	for _, opt := range opts {
		opt(b)
	}
	return b
}

// Start begins the timer and rendering. Repeated calls, including calls after
// [Bar.Stop], have no effect. Titles and progress set before Start are retained.
func (b *Bar) Start() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.started || b.stopped {
		return
	}
	b.started = true
	b.startTime = time.Now()
	b.render(false)
	if b.interactive && b.err == nil {
		b.stopMonitor = make(chan struct{})
		b.monitorDone = make(chan struct{})
		go b.monitor()
	}
}

func (b *Bar) monitor() {
	defer close(b.monitorDone)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-b.stopMonitor:
			return
		case <-ticker.C:
			b.mu.Lock()
			b.render(false)
			done := b.stopped || b.err != nil
			b.mu.Unlock()
			if done {
				return
			}
		}
	}
}

// Stop finalizes the display, joins the timer goroutine, and returns [Bar.Err].
// If failed is false and progress is incomplete, the result is marked aborted.
// The first call determines the final display; subsequent calls wait for
// shutdown and return the current error. Stop before [Bar.Start] produces no
// progress output.
func (b *Bar) Stop(failed bool) error {
	b.mu.Lock()
	if !b.stopped {
		b.stopped = true
		b.failed = failed
		b.aborted = !failed && b.current < b.total
		b.render(true)
		if b.stopMonitor != nil {
			close(b.stopMonitor)
		}
	}
	done := b.monitorDone
	b.mu.Unlock()
	if done != nil {
		<-done
	}
	return b.Err()
}

// Err returns the first output error, including [io.ErrShortWrite]. After an
// output error, further writes are suppressed.
func (b *Bar) Err() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.err
}

// Increment advances progress by one, up to the total. It may be called before
// [Bar.Start]. Calls after [Bar.Stop] have no effect.
func (b *Bar) Increment() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return
	}
	if b.current < b.total {
		b.current++
	}
	b.render(false)
}

// SetTitle updates the title. Line breaks and control characters are replaced
// with spaces. It may be called before [Bar.Start]; calls after [Bar.Stop] have
// no effect.
func (b *Bar) SetTitle(text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return
	}
	b.title = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, text)
	b.render(false)
}

// Printf prints a formatted message followed by a newline, temporarily clearing
// an active progress bar. Before [Bar.Start] and after [Bar.Stop], it prints only
// the message. Output errors are available through [Bar.Err].
func (b *Bar) Printf(format string, args ...any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.interactive && b.started && !b.stopped {
		b.write("\r\033[K")
	}
	b.write(fmt.Sprintf(format, args...) + "\n")
	b.render(false)
}

// write and render require b.mu to be held.
func (b *Bar) write(text string) {
	if b.err != nil {
		return
	}
	n, err := io.WriteString(b.w, text)
	if err == nil && n < len(text) {
		err = io.ErrShortWrite
	}
	b.err = err
}

func (b *Bar) render(final bool) {
	if !b.interactive || !b.started || b.err != nil || (b.stopped && !final) {
		return
	}

	columns := b.columns
	if columns == 0 {
		columns = 80
		if f, ok := b.w.(*os.File); ok {
			if w, _, err := term.GetSize(int(f.Fd())); err == nil && w > 0 {
				columns = w
			}
		}
	}
	lineWidth := columns - 1
	percent := 1.0
	if b.total > 0 {
		percent = float64(b.current) / float64(b.total)
	}
	marker := ""
	if final {
		if b.failed {
			marker = "✗︎"
		} else if b.aborted {
			marker = "⚠︎"
		}
	}
	stats := fmt.Sprintf("%d/%d [%d%%] in %s", b.current, b.total, int(percent*100), formatTime(time.Since(b.startTime)))
	if marker != "" {
		stats = "(!) " + stats
	}

	line := clipText(stats, lineWidth)
	if lineWidth >= len(stats)+3 {
		barWidth := min(40, lineWidth-len(stats)-3)
		title := clipText(b.title, lineWidth-len(stats)-min(barWidth, 8)-4)
		if title != "" {
			barWidth = min(40, lineWidth-len(stats)-textWidth(title)-4)
		}
		filled := min(int(float64(barWidth)*percent), barWidth)
		body := strings.Repeat("█", filled) + strings.Repeat(" ", barWidth-filled)
		if marker != "" && barWidth >= textWidth(marker) {
			filled = min(filled, barWidth-textWidth(marker))
			body = strings.Repeat("█", filled) + marker + strings.Repeat(" ", barWidth-filled-textWidth(marker))
		}
		line = "|" + body + "| " + stats
		if title != "" {
			line = title + " " + line
		}
	}
	text := "\r" + line + "\033[K"
	if final {
		text += "\n"
	}
	b.write(text)
}

func formatTime(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	s := int(d / time.Second)
	return fmt.Sprintf("%dm%ds", s/60, s%60)
}

// textWidth counts terminal columns. Emoji sequences may be overestimated, so
// clipping leaves extra room rather than letting them wrap.
func textWidth(text string) int {
	n := 0
	for _, r := range text {
		n += runeWidth(r)
	}
	return n
}

func runeWidth(r rune) int {
	// Emoji presentation and keycap marks can widen the preceding character.
	if r == '\ufe0f' || r == '\u20e3' {
		return 1
	}
	// Regional indicators occupy two columns alone; pairs form a single flag.
	if r >= '\U0001f1e6' && r <= '\U0001f1ff' {
		return 2
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	}
	return 1
}

func clipText(text string, columns int) string {
	if columns <= 0 {
		return ""
	}
	if textWidth(text) <= columns {
		return text
	}
	suffix := ""
	if columns > 3 {
		columns -= 3
		suffix = "..."
	}
	var clipped strings.Builder
	for _, r := range text {
		w := runeWidth(r)
		if w > columns {
			break
		}
		clipped.WriteRune(r)
		columns -= w
	}
	return clipped.String() + suffix
}
