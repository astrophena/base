// Copyright 2023 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package unionfs reads several file systems as one.
package unionfs

import (
	"io/fs"
)

var _ fs.ReadDirFS = FS{}

// FS reads filesystems in slice order, returning the first successful open.
// It must contain at least one filesystem. Directory reads merge entries,
// keeping the first occurrence of each name. Do not modify the slice while
// it is in use.
type FS []fs.FS

// Sub combines the subtrees at dirs in fsys, in the given order. All paths
// must exist. It returns the first error from [fs.Stat] or [fs.Sub].
func Sub(fsys fs.FS, dirs ...string) (FS, error) {
	var subs FS
	for _, dir := range dirs {
		if _, err := fs.Stat(fsys, dir); err != nil {
			return nil, err
		}
		sub, err := fs.Sub(fsys, dir)
		if err != nil {
			return nil, err
		}
		subs = append(subs, sub)
	}
	return subs, nil
}

// Open returns the first file successfully opened as name. Errors from earlier
// filesystems do not prevent later attempts. If all fail, Open returns the
// first error. The caller must close the returned file.
func (fsys FS) Open(name string) (fs.File, error) {
	var errOut error
	for _, sub := range fsys {
		f, err := sub.Open(name)
		if err == nil {
			return f, nil
		}
		if errOut == nil {
			errOut = err
		}
	}
	return nil, errOut
}

// ReadDir merges directory entries named name. Entries retain each filesystem's
// order and filesystem precedence; the merged list is not globally sorted.
// If any entries are found, read errors are suppressed. Otherwise it returns
// the last read error, if any.
func (fsys FS) ReadDir(name string) ([]fs.DirEntry, error) {
	var (
		all  []fs.DirEntry
		seen map[string]bool
	) // seen[name] is true if name is listed in all; lazily initialized
	var errOut error
	for _, sub := range fsys {
		list, err := fs.ReadDir(sub, name)
		if err != nil {
			errOut = err
		}
		if len(all) == 0 {
			all = append(all, list...)
		} else {
			if seen == nil {
				// Initialize seen only after we get two different directory listings.
				seen = make(map[string]bool)
				for _, d := range all {
					seen[d.Name()] = true
				}
			}
			for _, d := range list {
				name := d.Name()
				if !seen[name] {
					seen[name] = true
					all = append(all, d)
				}
			}
		}
	}
	if len(all) > 0 {
		return all, nil
	}
	return nil, errOut
}
