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

	// Go's own clock stands still while the computer sleeps.
	err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &since)
	if err != nil {
		return 0, fmt.Errorf("read CLOCK_BOOTTIME: %w", err)
	}

	return time.Duration(since.Nano()), nil
}
