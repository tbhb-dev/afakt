// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package process checks and ends processes on Windows hosts.
package process

import (
	"context"
	"errors"
	"fmt"
)

// System is the process driver for Windows.
type System struct{}

// Groups reports that this system can't end a process with all its children.
func (System) Groups() bool { return false }

// Signed is unsupported, because no caller checks Windows signatures yet.
func (System) Signed(_ context.Context, path, _ string) (bool, error) {
	return false, fmt.Errorf("check the signature of %q: %w", path, errors.ErrUnsupported)
}
