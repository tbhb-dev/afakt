// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin || !cgo

package host_test

import "testing"

// checkForbidden calls forbid. No other system has windows to ask about.
func checkForbidden(t *testing.T, forbid func() error) {
	t.Helper()

	err := forbid()
	if err != nil {
		t.Fatal(err)
	}
}
