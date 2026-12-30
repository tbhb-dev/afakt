// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package memory

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func total() (uint64, error) {
	var system unix.Sysinfo_t

	err := unix.Sysinfo(&system)
	if err != nil {
		return 0, fmt.Errorf("sysinfo: %w", err)
	}

	// Totalram counts in units of this many bytes.
	return system.Totalram * uint64(system.Unit), nil
}
