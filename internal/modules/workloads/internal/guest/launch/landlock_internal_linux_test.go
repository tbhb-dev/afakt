// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package launch //nolint:testpackage // Tests the unexported checks.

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

func TestWideRulesValid(t *testing.T) {
	t.Parallel()

	var limits Landlock

	limits.Rules = RulesWide
	if !limits.valid() {
		t.Error("wide rules should be valid")
	}
}
