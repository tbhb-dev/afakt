// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package folders prepares afakt's folders on Windows.
package folders

import "go.tbhb.dev/afakt/internal/driver/folders"

// Windows keeps 108 bytes for a socket's path, with the zero byte at its end.
const socketLimit = 107

// Resolver is the folders driver for Windows.
type Resolver struct{}

// CheckSocket refuses a path that is too long for a Unix socket.
func (Resolver) CheckSocket(path string) error {
	return folders.LimitSocket(path, socketLimit) //nolint:wrapcheck // It names the path.
}

// PrepareDirectory creates a directory with the access rules of its parent.
func (Resolver) PrepareDirectory(path string) error {
	return folders.Create(path) //nolint:wrapcheck // It names the path.
}
