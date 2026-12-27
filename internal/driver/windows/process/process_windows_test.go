// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/driver/windows/process"
)

const (
	roleKey = "AFAKT_TEST_CHILD"
	sleeper = "sleep"    // Waits until something ends it.
	detach  = "detacher" // Starts a detached sleeper, and prints its ID or why it can't.
	denied  = "denied"   // The job forbids a detached start.
)

// TestMain is also the child.
func TestMain(m *testing.M) {
	role := os.Getenv(roleKey)
	if role == "" {
		os.Exit(m.Run())
	}

	if role == detach {
		startSleeper()
	}

	// An empty select would end at once: Go calls it a deadlock.
	time.Sleep(time.Hour)
}

func startSleeper() {
	// Wait for the input to close: the test may have to put this process in a job.
	_, _ = io.ReadAll(os.Stdin)

	child := itself(context.Background(), sleeper) // It has to outlive this one.

	process.System{}.Detach(child)

	if errors.Is(child.Start(), os.ErrPermission) {
		fmt.Println(denied)
	} else if child.Process != nil {
		fmt.Println(child.Process.Pid)
	}
}

// itself returns this test's own program, as a child with a role.
func itself(ctx context.Context, role string) *exec.Cmd {
	//nolint:gosec // It starts itself, as the child in a job.
	child := exec.CommandContext(ctx, os.Args[0])
	child.Env = []string{roleKey + "=" + role}

	return child
}

func command(t *testing.T, role string) *exec.Cmd {
	t.Helper()

	child := itself(t.Context(), role)

	// The test's context ends first, which kills the process.
	t.Cleanup(func() { _ = child.Wait() })

	return child
}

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

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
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

		_, err = process.System{}.Identity(pid)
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
		signed, err := process.System{}.Signed(t.Context(), os.Args[0], requirement)
		if signed || !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("requirement %q gave %t, %v; want unsupported", requirement, signed, err)
		}
	}

	if (process.System{}).Groups() {
		t.Error("Windows can't end a process group")
	}
}
