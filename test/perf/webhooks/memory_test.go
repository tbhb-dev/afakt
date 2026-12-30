// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhooks_test

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

const mebibyte = 1 << 20

// memory reads a value of the process's status, such as VmRSS, in bytes.
func memory(t *testing.T, pid int, name string) int {
	t.Helper()

	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		t.Fatal(err)
	}

	for line := range strings.Lines(string(data)) {
		value, found := strings.CutPrefix(line, name+":")
		if !found {
			continue
		}

		kibibytes, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(value), " kB"))
		if err != nil {
			t.Fatal(err)
		}

		return kibibytes << 10
	}

	t.Fatal("the status has no", name)

	return 0
}

// growth measures how far the memory of the process rises above what it has now. The
// returned function reports it, from the kernel's own record of the peak.
func growth(t *testing.T, pid int) func() int {
	t.Helper()

	time.Sleep(time.Second) // What the start left behind settles.

	// This sets the peak back to the present value.
	err := os.WriteFile(fmt.Sprintf("/proc/%d/clear_refs", pid), []byte("5"), 0)
	if err != nil {
		t.Fatal(err)
	}

	before := memory(t, pid, "VmRSS")

	return func() int {
		t.Helper()

		peak := memory(t, pid, "VmHWM")
		t.Logf("VmRSS %.1f MiB before, peak %.1f MiB, growth %.1f MiB",
			float64(before)/mebibyte, float64(peak)/mebibyte, float64(peak-before)/mebibyte)

		return peak - before
	}
}
