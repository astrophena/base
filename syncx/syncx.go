// © 2024 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package syncx

import (
	"sync"

	"github.com/go4org/hashtriemap"
)

// Protect guards val. All shared access to data referenced by val must go
// through ReadAccess or WriteAccess.
func Protect[T any](val T) Protected[T] {
	return Protected[T]{
		val: val,
	}
}

// Protected guards a value with a read/write mutex. Its zero value guards the
// zero value of T. A Protected must not be copied after first use.
type Protected[T any] struct {
	mu  sync.RWMutex
	val T
}

// ReadAccess calls f with the value under a read lock. f must not modify
// shared data, keep references for later access, or call p's access methods.
func (p *Protected[T]) ReadAccess(f func(T)) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	f(p.val)
}

// WriteAccess calls f under a write lock. f receives a copy of T; assigning
// to it does not replace the stored value. Use a pointer, map, or slice to
// change the stored data. f must not keep shared references after returning
// or call p's access methods.
func (p *Protected[T]) WriteAccess(f func(T)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f(p.val)
}

// Lazy computes and caches a value once. Its zero value is ready to use, and
// its methods are safe for concurrent use. A Lazy must not be copied after
// first use. Get and GetErr share the cached result.
type Lazy[T any] struct {
	once sync.Once
	val  T
	err  error
}

// Get returns the cached value, calling f once to initialize it. Concurrent
// calls wait for f to return. If f panics, later calls return the zero value
// without retrying.
func (l *Lazy[T]) Get(f func() T) T {
	l.once.Do(func() { l.val = f() })
	return l.val
}

// GetErr returns the cached value and error, calling f once to initialize them.
// Errors are cached without retrying. If Get initialized the value, the error
// is nil. Panics behave as described in [Lazy.Get].
func (l *Lazy[T]) GetErr(f func() (T, error)) (T, error) {
	l.once.Do(func() { l.val, l.err = f() })
	return l.val, l.err
}

// LimitedWaitGroup waits for work while limiting the number of active workers.
// Create one with [NewLimitedWaitGroup]; its zero value cannot start work.
// A LimitedWaitGroup must not be copied after first use. As with [sync.WaitGroup],
// start new work before calling Wait on a group with no active workers.
type LimitedWaitGroup struct {
	wg      sync.WaitGroup
	workers chan struct{}
}

// NewLimitedWaitGroup returns a group with limit worker slots. Use a positive
// limit: a negative limit panics, and zero makes Go and positive Add calls block.
func NewLimitedWaitGroup(limit int) *LimitedWaitGroup {
	return &LimitedWaitGroup{
		workers: make(chan struct{}, limit),
	}
}

// Go starts a new goroutine that executes f.
// It blocks if the number of active goroutines reaches the concurrency limit.
func (lwg *LimitedWaitGroup) Go(f func()) {
	lwg.Add(1)
	go func() {
		defer lwg.Done()
		f()
	}()
}

// Add reserves delta worker slots, blocking until they are available.
// Pair each slot with a Done call. Nonpositive deltas do nothing.
func (lwg *LimitedWaitGroup) Add(delta int) {
	for range delta {
		lwg.workers <- struct{}{}
		lwg.wg.Add(1)
	}
}

// Done releases one worker slot. It blocks if there is no reserved slot.
func (lwg *LimitedWaitGroup) Done() {
	<-lwg.workers
	lwg.wg.Done()
}

// Wait blocks until all worker slots have been released.
func (lwg *LimitedWaitGroup) Wait() { lwg.wg.Wait() }

// Map stores typed keys and values for concurrent use. Its zero value is ready
// to use. A Map must not be copied after first use. Callers must synchronize
// changes to data referenced by stored values.
type Map[K comparable, V any] struct {
	m hashtriemap.HashTrieMap[K, V]
}

// Load returns the value for key and whether it was present.
func (m *Map[K, V]) Load(key K) (value V, ok bool) { return m.m.Load(key) }

// Store sets the value for key, replacing any previous value.
func (m *Map[K, V]) Store(key K, value V) { m.m.Store(key, value) }

// LoadOrStore returns the existing value for key, or stores and returns value.
// loaded reports whether the key was already present.
func (m *Map[K, V]) LoadOrStore(key K, value V) (actual V, loaded bool) {
	return m.m.LoadOrStore(key, value)
}

// LoadAndDelete deletes key and returns its previous value and whether it existed.
func (m *Map[K, V]) LoadAndDelete(key K) (value V, loaded bool) { return m.m.LoadAndDelete(key) }

// Delete removes key if it is present.
func (m *Map[K, V]) Delete(key K) { m.m.Delete(key) }

// Range calls f for each entry in unspecified order, stopping when f returns
// false. It can observe concurrent changes and does not take a snapshot.
// See [sync.Map.Range].
func (m *Map[K, V]) Range(f func(key K, value V) bool) { m.m.Range(f) }
