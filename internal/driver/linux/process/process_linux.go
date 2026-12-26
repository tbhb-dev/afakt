// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package process checks and ends processes on Linux hosts.
package process

import (
	"context"
	"errors"
	"fmt"
)

// System is the process driver for Linux.
type System struct{}

// Groups reports that this system can end a process with all its children.
func (System) Groups() bool { return true }

// Signed is unsupported, because Linux programs carry no Apple signature.
func (System) Signed(_ context.Context, path, _ string) (bool, error) {
	return false, fmt.Errorf("check the signature of %q: %w", path, errors.ErrUnsupported)
}
