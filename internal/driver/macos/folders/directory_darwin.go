// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package folders prepares afakt's folders on macOS.
package folders

import (
	"context"
	"net"
	"os"
	"syscall"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

// macOS keeps 104 bytes for a socket's path, with the zero byte at its end.
const socketLimit = 103

// Resolver is the folders driver for macOS.
type Resolver struct{}

// CheckSocket refuses a path that is too long for a Unix socket.
func (Resolver) CheckSocket(path string) error {
	return folders.LimitSocket(path, socketLimit) //nolint:wrapcheck // It names the path.
}

// ListenSocket opens a socket as [folders.ListenSocket] does.
func (Resolver) ListenSocket(ctx context.Context, path string) (net.Listener, error) {
	return folders.ListenSocket(ctx, path, owned) //nolint:wrapcheck // The caller adds the path.
}

// PrepareDirectory creates a private directory. It refuses a symbolic link or
// another user's directory, and sets the mode to 0700.
func (Resolver) PrepareDirectory(path string) error {
	err := folders.Create(path)
	if err != nil {
		return err //nolint:wrapcheck // It names the path.
	}

	//nolint:wrapcheck // It names the path.
	return folders.Secure(path, syscall.O_DIRECTORY|syscall.O_NOFOLLOW, owned)
}

func owned(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)

	return ok && int(stat.Uid) == os.Geteuid()
}
