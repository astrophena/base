// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package ctxkey

import (
	"context"
	"fmt"
	"reflect"
)

// Key identifies a context value of type Value.
// A zero Key uses Value's type as the context key. Use a type declared in your
// package to avoid key collisions.
type Key[Value any] struct {
	name   *stringer[string]
	defVal *Value
}

// New returns a unique key with defaultValue as its default. Keys with the
// same name are still distinct. name is for debugging; an empty name uses
// the value type's name.
func New[Value any](name string, defaultValue Value) Key[Value] {
	// The name pointer distinguishes keys with the same name.
	key := Key[Value]{
		name: new(stringer[string]),
	}
	if name == "" {
		name = reflect.TypeFor[Value]().String()
	}
	key.name.v = name
	if v := reflect.ValueOf(defaultValue); v.IsValid() && !v.IsZero() {
		key.defVal = &defaultValue
	}
	return key
}

// contextKey uses pointer identity for constructed keys and type identity
// for zero keys.
func (key Key[Value]) contextKey() any {
	if key.name == nil {
		return reflect.TypeFor[Value]()
	} else {
		return key.name
	}
}

// WithValue returns a child of parent that associates key with val, like
// [context.WithValue].
func (key Key[Value]) WithValue(parent context.Context, val Value) context.Context {
	return context.WithValue(parent, key.contextKey(), stringer[Value]{
		val,
	})
}

// ValueOk returns key's value from ctx and reports whether it was set.
// If absent, it returns the key's default value and false.
func (key Key[Value]) ValueOk(ctx context.Context) (v Value, ok bool) {
	vv, ok := ctx.Value(key.contextKey()).(stringer[Value])
	if !ok && key.defVal != nil {
		vv.v = *key.defVal
	}
	return vv.v, ok
}

// Value returns key's value from ctx, or its default if absent.
func (key Key[Value]) Value(ctx context.Context) (v Value) {
	v, _ = key.ValueOk(ctx)
	return v
}

// Has reports whether key has a value in ctx.
func (key Key[Value]) Has(ctx context.Context) (ok bool) {
	_, ok = key.ValueOk(ctx)
	return ok
}

// String returns the name of the key.
func (key Key[Value]) String() string {
	if key.name == nil {
		return reflect.TypeFor[Value]().String()
	}
	return key.name.String()
}

// stringer lets context print keys and values without reflection.
// The wrapper also distinguishes an explicit nil value from a missing key.
type stringer[T any] struct {
	v T
}

func (v stringer[T]) String() string { return fmt.Sprint(v.v) }
