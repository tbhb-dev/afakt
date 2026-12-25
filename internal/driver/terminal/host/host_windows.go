// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the terminal driver of the system that runs the program.
package host

import (
	"errors"
	"fmt"
	"time"
)

var errNoDriver = fmt.Errorf("prompts on Windows aren't supported yet: %w", errors.ErrUnsupported)

// Check returns an error, because Windows has no driver yet.
func Check(int) error { return errNoDriver }

// Read returns an error, because Windows has no driver yet.
func Read(int, time.Duration, []byte) (int, error) { return 0, errNoDriver }

// KeepLines returns an error, because Windows has no driver yet.
func KeepLines(int) error { return errNoDriver }
