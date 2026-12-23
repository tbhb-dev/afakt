// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package launch //nolint:testpackage // Tests the unexported ABI check.

import (
	"errors"
	"testing"
)

func TestKernelTooOld(t *testing.T) {
	t.Parallel()

	old, oldest := checkABI(minimumABI-1), checkABI(minimumABI)
	if !errors.Is(old, ErrLandlockUnavailable) || oldest != nil {
		t.Errorf("one version too old: %v, the oldest: %v", old, oldest)
	}
}
