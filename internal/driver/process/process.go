// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package process describes how a host system checks and ends another process. The
// package host picks the driver of the system that a program is built for.
package process

import "context"

// System is what each system's driver offers.
type System interface {
	// Groups reports whether this system can end a process with all its children.
	Groups() bool
	// Signed reports whether the file at path meets an Apple code requirement. Every
	// file meets an empty one. Linux and Windows return [errors.ErrUnsupported].
	Signed(ctx context.Context, path, requirement string) (bool, error)
}
