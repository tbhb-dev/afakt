// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"io"
	"os"
	"testing"
)

const slotHolder = "AFAKT_TEST_SLOT_HOLDER"

// With the variable set, the test binary stands in for a supervisor: it holds
// what it inherited until its input closes.
func TestMain(m *testing.M) {
	if os.Getenv(slotHolder) != "" {
		_, _ = os.Stdout.WriteString("up")
		_, _ = io.Copy(io.Discard, os.Stdin)

		os.Exit(0)
	}

	if startedAsSupervisor() {
		os.Exit(superviseStandIn())
	}

	// No test makes a scope in the user manager of the computer that runs it.
	_ = os.Setenv("XDG_RUNTIME_DIR", os.DevNull)

	os.Exit(m.Run())
}
