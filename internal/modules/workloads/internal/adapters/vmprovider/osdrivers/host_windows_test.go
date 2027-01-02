// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/host"
	jobhost "go.tbhb.dev/afakt/internal/platform/osdrivers/jobobject/host"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

const (
	helperVariable = "AFAKT_TEST_HOST_HELPER"
	childRead      = 2
	childRefused   = 3
	childTimeoutMs = 15_000
)

// tryToLeave checks the job before attempting to start a detached child.
func tryToLeave() string {
	err := osdrivers.LeaveService(context.Background(), nil, "")
	switch {
	case err == nil:
		return startDetached()
	case errors.Is(err, workloads.ErrNoBreakaway):
		return workloads.ErrNoBreakaway.Error()
	default:
		return err.Error()
	}
}

// actAsHost plays the part that the variable names. It returns the exit code, and
// whether there was a part to play.
func actAsHost() (int, bool) {
	switch os.Getenv(helperVariable) {
	case "spawn":
		life := osdrivers.Life()
		defer func() { _ = life.Close() }()

		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')

		if problem := spawnInheritingChild(); problem != "" {
			_, _ = os.Stdout.WriteString(problem + "\n")

			return 1, true
		}

		_, err := io.Copy(os.Stdout, life)
		if err != nil {
			return 1, true
		}
	case "leave":
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		_, _ = os.Stdout.WriteString(tryToLeave() + "\n")
	case "child":
		if n, _ := io.Copy(io.Discard, osdrivers.Life()); n > 0 {
			return childRead, true
		}

		return childRefused, true
	case "start":
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		_, _ = os.Stdout.WriteString(startDetached() + "\n")
	default:
		return 0, false
	}

	return 0, true
}

// spawnInheritingChild starts a child with handle inheritance enabled and no
// handle list, so any handle still marked inheritable reaches it.
func spawnInheritingChild() string {
	self, err := os.Executable()
	if err == nil {
		err = os.Setenv(helperVariable, "child")
	}

	var args *uint16

	if err == nil {
		args, err = windows.UTF16PtrFromString(windows.EscapeArg(self))
	}

	var startup windows.StartupInfo

	_ = windows.GetStartupInfo(&startup)
	startup = windows.StartupInfo{Cb: startup.Cb}

	var proc windows.ProcessInformation

	if err == nil {
		err = windows.CreateProcess(nil, args, nil, nil, true, 0, nil, nil, &startup, &proc)
	}

	if err != nil {
		return err.Error()
	}

	_ = windows.CloseHandle(proc.Thread)
	defer func() { _ = windows.CloseHandle(proc.Process) }()

	return waitChild(proc.Process)
}

func waitChild(proc windows.Handle) string {
	event, err := windows.WaitForSingleObject(proc, childTimeoutMs)
	if err != nil || event != windows.WAIT_OBJECT_0 {
		_ = windows.TerminateProcess(proc, 1)

		return fmt.Sprintf("wait: %d %v", event, err)
	}

	var code uint32

	err = windows.GetExitCodeProcess(proc, &code)
	if err != nil || code != childRefused {
		return fmt.Sprintf("child exited %d (%v)", code, err)
	}

	return ""
}

// startDetached starts a program as a supervisor is started, and says what came of it.
func startDetached() string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	self, err := os.Executable()
	if err != nil {
		return err.Error()
	}

	cmd := exec.CommandContext(ctx, self, "-test.run=^$")
	cmd.Env = []string{}
	process.Detach(cmd)

	err = osdrivers.StartError(cmd.Start())
	if err != nil {
		return err.Error()
	}

	err = cmd.Wait()
	if err != nil {
		return err.Error()
	}

	return "started"
}

func helper(t *testing.T, role string) (*exec.Cmd, io.WriteCloser, *bufio.Reader, *os.File) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 20*time.Second)
	t.Cleanup(cancel)

	self, err := os.Executable()
	check(t, err)

	cmd := exec.CommandContext(ctx, self)
	cmd.Env = append(os.Environ(), helperVariable+"="+role)

	input, err := cmd.StdinPipe()
	check(t, err)

	output, err := cmd.StdoutPipe()
	check(t, err)

	life, lifeEnd, err := os.Pipe()
	check(t, err)

	defer func() { _ = life.Close() }()

	osdrivers.ShareLife(cmd, life)
	check(t, cmd.Start())
	t.Cleanup(func() {
		_ = lifeEnd.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	return cmd, input, bufio.NewReader(output), lifeEnd
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func line(t *testing.T, output *bufio.Reader) string {
	t.Helper()

	got, err := output.ReadString('\n')
	check(t, err)

	return strings.TrimSpace(got)
}

// The computer that runs this may lack Hyper-V, and then both say what's missing.
func TestCheckWorkloads(t *testing.T) {
	t.Parallel()

	got, want := osdrivers.CheckWorkloads(), host.New("", "").CheckHost(t.Context())
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("CheckWorkloads() = %v; want the driver's %v", got, want)
	}
}

// Never: a program that a supervisor starts reads from the worker's pipe.
func TestChildCannotReadLife(t *testing.T) {
	t.Parallel()

	_, input, output, lifeEnd := helper(t, "spawn")

	_, err := io.WriteString(lifeEnd, "from the worker\n")
	check(t, err)
	check(t, lifeEnd.Close())

	_, err = io.WriteString(input, "go\n")
	check(t, err)

	if got := line(t, output); got != "from the worker" {
		t.Fatal(got)
	}
}

// Safety: a job that allows no breakaway gives a reason that says what to do, and no program that would end with it.
func TestStartError(t *testing.T) {
	t.Parallel()

	job, err := jobhost.NewLimited(jobhost.Limits{Memory: 0, Processes: 0})
	check(t, err)

	t.Cleanup(func() { check(t, job.Close()) })

	cmd, input, output, _ := helper(t, "start")
	check(t, job.Add(cmd.Process))

	_, err = io.WriteString(input, "go\n")
	check(t, err)

	got := line(t, output)
	if !strings.Contains(got, "start afakt from outside it") ||
		!strings.Contains(got, "Access is denied") {
		t.Error("the refusal reads:", got)
	}

	if err := osdrivers.StartError(nil); err != nil {
		t.Error("no error became one:", err)
	}
}

func TestVMImageName(t *testing.T) {
	t.Parallel()

	for arch, want := range map[string]string{"amd64": "hyperv-amd64", "arm64": "hyperv-arm64"} {
		if got := osdrivers.VMImageName(arch); got != want {
			t.Errorf("VMImageName(%q) = %q; want %q", arch, got, want)
		}
	}
}

// Safety: a worker in a restrictive job refuses before trying to start a child.
// Liveness: a worker whose job allows breakaway starts a detached child.
func TestLeaveServiceNeedsABreakaway(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		flags uint32
		want  string
	}{
		{"forbidden", 0, workloads.ErrNoBreakaway.Error()},
		{"allowed", windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK, "started"},
		{"silent", windows.JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK, "started"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			job, err := windows.CreateJobObject(nil, nil)
			check(t, err)
			t.Cleanup(func() { check(t, windows.CloseHandle(job)) })

			var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION

			limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | tc.flags
			_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
				uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
			check(t, err)

			cmd, input, output, _ := helper(t, "leave")
			check(t, cmd.Process.WithHandle(func(handle uintptr) {
				err = windows.AssignProcessToJobObject(job, windows.Handle(handle))
			}))
			check(t, err)

			check(t, input.Close())
			if got := line(t, output); got != tc.want {
				t.Errorf("LeaveService then start = %q, want %q", got, tc.want)
			}
		})
	}
}
