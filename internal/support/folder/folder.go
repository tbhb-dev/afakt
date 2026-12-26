// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package folder does with folders and sockets what more than one host system
// does the same way. Its callers are those systems' drivers.
package folder

import (
	"fmt"
	"os"
)

// PrivateMode gives a directory to its owner alone.
const PrivateMode os.FileMode = 0o700

// Create makes a directory and its missing parents with PrivateMode.
func Create(path string) error {
	err := os.MkdirAll(path, PrivateMode)
	if err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	return nil
}

// LimitSocket refuses a socket's path that has more than limit bytes.
func LimitSocket(path string, limit int) error {
	if len(path) > limit {
		return fmt.Errorf("socket %q has %d bytes and exceeds the %d-byte limit: %w",
			path, len(path), limit, os.ErrInvalid)
	}

	return nil
}
