// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package memory

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func total() (uint64, error) {
	size, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0, fmt.Errorf("sysctl hw.memsize: %w", err)
	}

	return size, nil
}
