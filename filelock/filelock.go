// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

// Package filelock acquires file locks without waiting.
package filelock

import (
	"errors"
	"os"
)

// ErrLocked means the lock is already held.
var ErrLocked = errors.New("file is locked")

// Acquire acquires an exclusive lock on path without waiting.
// It creates a missing file with mode 0644 and returns [ErrLocked] if the lock
// is already held. Other filesystem errors are returned unchanged.
//
// Locks are advisory on Unix and mandatory on Windows.
//
// Close the returned file to release the lock. The file remains on disk;
// do not remove it while other callers may still be using it.
// All callers must cooperate by locking the same file.
func Acquire(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}

	if err := lock(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// IsLocked reports whether another file descriptor holds a lock on path.
// A missing or unreadable file is treated as unlocked.
// The result is a snapshot; use [Acquire] to claim a lock.
func IsLocked(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	return errors.Is(lock(f), ErrLocked)
}
