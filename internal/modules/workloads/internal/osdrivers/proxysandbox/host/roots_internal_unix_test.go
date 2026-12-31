// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package host

import "testing"

// The proxy finds authorities to trust while it can still read them, or it doesn't start.
func TestLoadRoots(t *testing.T) {
	t.Parallel()

	err := loadRoots()
	if err != nil {
		t.Error(err)
	}
}
