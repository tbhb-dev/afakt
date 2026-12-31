// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package jobobject_test

import (
	"math"
	"os"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/windows/jobobject"
)

func TestNew(t *testing.T) {
	t.Parallel()

	job, err := jobobject.New()
	if err != nil {
		t.Fatal(err)
	}

	err = windows.CloseHandle(job)
	if err != nil {
		t.Error(err)
	}
}

// This process runs, without a debugger. No process has an ID as high as the other.
func TestProcessCalls(t *testing.T) {
	t.Parallel()

	const none = math.MaxInt32 - 3

	if len(jobobject.Threads(os.Getpid())) == 0 || len(jobobject.Threads(none)) != 0 {
		t.Error("want threads for this process alone")
	}

	if jobobject.Debugged(os.Getpid()) || jobobject.Debugged(none) {
		t.Error("want no debugger")
	}

	resumed, err := jobobject.Resume(none)
	if resumed != 0 || err != nil {
		t.Errorf("resumed %d threads of no process, %v", resumed, err)
	}
}
