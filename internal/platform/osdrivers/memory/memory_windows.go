// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package memory

import (
	"errors"
	"fmt"

	"github.com/nats-io/nats-server/v2/server/sysmem"
)

var errNoAnswer = errors.New("the system didn't answer")

func total() (uint64, error) {
	// It asks GlobalMemoryStatusEx, and answers 0 if that fails.
	size := sysmem.Memory()
	if size <= 0 {
		return 0, fmt.Errorf("GlobalMemoryStatusEx: %w", errNoAnswer)
	}

	return uint64(size), nil
}
