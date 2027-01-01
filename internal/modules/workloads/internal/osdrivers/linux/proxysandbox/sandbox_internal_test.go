// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package proxysandbox

import (
	"os"
	"runtime"
	"strconv"
	"testing"
)

func TestProcessID(t *testing.T) {
	t.Parallel()

	got := processID()
	if got == 0 || strconv.FormatUint(uint64(got), 10) != strconv.Itoa(os.Getpid()) {
		t.Errorf("got %d, want %d", got, os.Getpid())
	}
}

func TestPrepare(t *testing.T) {
	t.Parallel()

	before := runtime.GOMAXPROCS(0)

	prepare()

	if after := runtime.GOMAXPROCS(0); after != before {
		t.Errorf("GOMAXPROCS changed from %d to %d", before, after)
	}
}
