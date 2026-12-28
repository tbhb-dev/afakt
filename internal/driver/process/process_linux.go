// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"context"
	"errors"
	"fmt"
)

// allEnded is always false: Linux accepts a signal to a group whose processes have all
// ended, so a refusal has another reason.
func allEnded(int) bool { return false }

// Linux programs carry no Apple signature.
func signed(_ context.Context, path, _ string) (bool, error) {
	return false, fmt.Errorf("check the signature of %q: %w", path, errors.ErrUnsupported)
}
