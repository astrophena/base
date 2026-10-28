// © 2025 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

// Package sse broadcasts server-sent events to connected HTTP clients.
package sse

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
)

const clientChanBuf = 16

// Streamer broadcasts events to connected HTTP clients. Create one with
// [NewStreamer]; the zero value cannot accept clients. Its methods are safe
// for concurrent use. A Streamer must not be copied after first use.
// Each client has a queue of 16 events; events sent to a full queue are dropped.
// New clients receive only events sent after they connect.
type Streamer struct {
	mu      sync.RWMutex
	clients map[chan string]struct{}
}

// NewStreamer creates a new, ready-to-use Streamer.
func NewStreamer() *Streamer {
	return &Streamer{
		clients: make(map[chan string]struct{}),
	}
}

// ErrStreamingUnsupported indicates that a response writer lacks [http.Flusher].
// [Streamer.ServeHTTP] writes its message in an HTTP 501 response.
var ErrStreamingUnsupported = errors.New("streaming unsupported: http.ResponseWriter does not implement http.Flusher")

// ServeHTTP serves events until r's context is canceled. The response writer
// must implement [http.Flusher]; otherwise ServeHTTP writes HTTP 501.
func (s *Streamer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, ErrStreamingUnsupported.Error(), http.StatusNotImplemented)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher.Flush()

	clientChan := make(chan string, clientChanBuf)

	s.mu.Lock()
	s.clients[clientChan] = struct{}{}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.clients, clientChan)
		s.mu.Unlock()
	}()

	for {
		select {
		case <-r.Context().Done():
			// Client has disconnected.
			return
		case msg := <-clientChan:
			fmt.Fprint(w, msg)
			flusher.Flush()
		}
	}
}

// Send broadcasts a "message" event. data must be a single line.
// Use [Streamer.SendJSON] for strings that contain newlines.
func (s *Streamer) Send(data string) {
	s.SendEvent("message", data)
}

// SendEvent queues an event for each connected client, dropping it if the
// client's queue is full. event and data must contain no line breaks.
func (s *Streamer) SendEvent(event, data string) {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "event: %s\n", event)
	fmt.Fprintf(&buf, "data: %s\n\n", data)
	msg := buf.String()

	s.broadcast(msg)
}

// SendJSON encodes v as JSON and sends it with [Streamer.SendEvent]. It returns
// encoding errors; a nil error does not guarantee delivery. event must contain
// no line breaks.
func (s *Streamer) SendJSON(event string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("sse: failed to marshal JSON: %w", err)
	}
	s.SendEvent(event, string(data))
	return nil
}

// broadcast sends a pre-formatted message to all clients.
// It uses a non-blocking send to prevent a slow client from blocking all others.
func (s *Streamer) broadcast(msg string) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for client := range s.clients {
		select {
		case client <- msg:
			// Message sent successfully.
		default:
			// Client's channel buffer is full. This indicates a slow client.
			// We drop the message for this client to avoid blocking the broadcast.
		}
	}
}

// ClientCount returns the number of currently connected clients.
func (s *Streamer) ClientCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.clients)
}
