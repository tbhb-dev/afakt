// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers_test

import (
	"os"
	"testing"
)

// TestMain is also the program of the tests of each system's host.
func TestMain(m *testing.M) {
	if code, acted := actAsHost(); acted {
		os.Exit(code)
	}

	os.Exit(m.Run())
}
