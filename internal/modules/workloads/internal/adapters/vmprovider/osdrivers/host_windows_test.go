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

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/host"
	jobhost "go.tbhb.dev/afakt/internal/platform/osdrivers/jobobject/host"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

const helperVariable = "AFAKT_TEST_HOST_HELPER"

// TestMain is also the program that the tests start.
func TestMain(m *testing.M) {
	if code, acted := actAsHost(); acted {
		os.Exit(code)
	}

	os.Exit(m.Run())
}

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
	case "start":
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		_, _ = os.Stdout.WriteString(startDetached() + "\n")
	default:
		return 0, false
	}

	return 0, true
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
