// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the process driver of the system that a program is built for.
package host

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/driver/process"
)

var _ process.System = system{}

// Groups reports whether this system can end a process with all its children.
func Groups() bool { return system{}.Groups() }

// Signed reports whether the file at path meets an Apple code requirement. Every file
// meets an empty one. Linux and Windows return [errors.ErrUnsupported].
func Signed(ctx context.Context, path, requirement string) (bool, error) {
	signed, err := system{}.Signed(ctx, path, requirement)

	return signed, errors.Join(err)
}
