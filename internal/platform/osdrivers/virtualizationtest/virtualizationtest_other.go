// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin

package virtualizationtest

import "testing"

// CapableMac reports false, because this computer isn't a Mac.
func CapableMac(t *testing.T) bool {
	t.Helper()

	return false
}
