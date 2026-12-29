// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package memory

import (
	"errors"
	"fmt"
)

// Windows has no named worker, so nothing asks yet.
func total() (uint64, error) {
	return 0, fmt.Errorf("read the total memory: %w", errors.ErrUnsupported)
}
