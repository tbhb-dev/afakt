// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottime

import (
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

func now() (time.Duration, error) {
	var since unix.Timespec

	// On macOS, this clock goes on while the computer sleeps, and Go's own doesn't.
	err := unix.ClockGettime(unix.CLOCK_MONOTONIC_RAW, &since)
	if err != nil {
		return 0, fmt.Errorf("read CLOCK_MONOTONIC_RAW: %w", err)
	}

	return time.Duration(since.Nano()), nil
}
