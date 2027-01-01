// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package virtualizationtest

import (
	"testing"

	"golang.org/x/sys/unix"
)

// CapableMac reports whether this computer is a Mac that can run virtual machines. It
// fails the test if macOS gives no clear answer.
func CapableMac(t *testing.T) bool {
	t.Helper()

	support, err := unix.SysctlUint32("kern.hv_support")
	if err != nil || support > 1 {
		t.Fatalf("sysctl kern.hv_support: %d %v", support, err)
	}

	return support == 1
}
