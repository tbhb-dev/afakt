// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/driver/process"
)

// startParent starts the child and returns a function that lets it go on and
// reads the line that it answers.
func startParent(t *testing.T, child *exec.Cmd) func() string {
	t.Helper()

	input, err := child.StdinPipe()
	check(t, err)

	output, err := child.StdoutPipe()
	check(t, err)
	check(t, child.Start())

	return func() string {
		check(t, input.Close())

		answer, _ := bufio.NewReader(output).ReadString('\n')

		return strings.TrimSpace(answer)
	}
}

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
		//nolint:gosec // The library takes these limits only as a bare address.
		_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
		check(t, err)

		helper := command(t, detach)
		answer := startParent(t, helper)

		var joined error

		check(t, helper.Process.WithHandle(func(member uintptr) {
			joined = windows.AssignProcessToJobObject(job, windows.Handle(member))
		}))
		check(t, joined)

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

		_, err = process.Identity(t.Context(), pid)
		if err != nil {
			t.Errorf("the detached child ended with its parent's job: %v", err)
		}

		child, err := os.FindProcess(pid)
		check(t, err)
		check(t, child.Kill())
	}
}

func TestSignatureCapabilityMatrix(t *testing.T) {
	t.Parallel()

	for _, requirement := range []string{"", "anchor apple"} {
		signed, err := process.Signed(t.Context(), os.Args[0], requirement)
		if signed || !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("requirement %q gave %t, %v; want unsupported", requirement, signed, err)
		}
	}

	if process.Groups() {
		t.Error("Windows can't end a process group")
	}
}
