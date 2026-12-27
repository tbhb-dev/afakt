// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the terminal driver of the system that runs the program.
package host

import (
	"errors"
	"fmt"
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/driver/windows/terminal"
)

var errNoDriver = fmt.Errorf("prompts on Windows aren't supported yet: %w", errors.ErrUnsupported)

// Check returns an error if [Read] can't wait for fd.
func Check(fd int) error {
	return terminal.Check(fd)
}

// Read waits for input at fd for a limited time and reads console key events once.
func Read(fd int, wait time.Duration, buf []byte) (int, error) {
	return terminal.Read(fd, wait, buf)
}

// Poll returns an error, because Windows has no driver for sessions yet.
func Poll(int, time.Duration, []byte) (int, error) { return 0, errNoDriver }

// KeepLines does nothing, because raw input doesn't change the output on Windows.
func KeepLines(int) error { return nil }

// ChildSignal returns nil, because Windows has no stop observation driver yet.
func ChildSignal() os.Signal { return nil }

// ResizeSignal returns nil, because Windows sends no such signal.
func ResizeSignal() os.Signal { return nil }

// CheckChild returns an error, because Windows has no driver yet.
func CheckChild(*os.Process) (bool, error) { return false, errNoDriver }
