// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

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

// actAsHost plays the part that the variable names. It returns the exit code, and
// whether there was a part to play.
func actAsHost() (int, bool) {
	switch os.Getenv(helperVariable) {
	case "life":
		// The supervisor's side: the pipe reads until the worker's end closes.
		_, _ = os.Stdout.WriteString("waiting\n")

		_, err := io.Copy(io.Discard, osdrivers.Life())
		if err != nil {
			return 1, true
		}

		_, _ = os.Stdout.WriteString("gone\n")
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

	_ = cmd.Wait()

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

// A supervisor reads the worker's pipe by its handle, and sees it end only with the worker's end.
func TestLife(t *testing.T) {
	t.Parallel()

	_, _, output, lifeEnd := helper(t, "life")

	if got := line(t, output); got != "waiting" {
		t.Fatal(got)
	}

	check(t, lifeEnd.Close())

	if got := line(t, output); got != "gone" {
		t.Fatal(got)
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
