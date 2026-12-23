// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"os"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/support/process"
)

// A job ends its processes when it closes. A detached child leaves a job that
// allows that, and where the job forbids it, the start fails.
func TestDetachInJob(t *testing.T) {
	t.Parallel()

	const kill = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE

	for _, limits := range []uint32{kill | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK, kill} {
		job, err := windows.CreateJobObject(nil, nil)
		check(t, err)

		var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION

		info.BasicLimitInformation.LimitFlags = limits
		_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
		check(t, err)

		helper := command(t, detach)
		answer := startParent(t, helper)

		//nolint:gosec // A process ID fits in 32 bits.
		member, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
			false, uint32(helper.Process.Pid))
		check(t, err)
		check(t, windows.AssignProcessToJobObject(job, member))
		check(t, windows.CloseHandle(member))

		got := answer()
		// This ends the helper, and whatever it started that's still in the job.
		check(t, windows.CloseHandle(job))

		if limits == kill {
			if got != denied {
				t.Errorf("the parent answered %q; want %q", got, denied)
			}

			continue
		}

		pid, err := strconv.Atoi(got)
		check(t, err)
		// Give the closed job the time to end what it holds.
		time.Sleep(time.Second)

		_, err = process.Identity(pid)
		if err != nil {
			t.Errorf("the detached child ended with its parent's job: %v", err)
		}

		child, err := os.FindProcess(pid)
		check(t, err)
		check(t, child.Kill())
	}
}
