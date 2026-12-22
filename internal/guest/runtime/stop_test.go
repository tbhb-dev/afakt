// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package runtime //nolint:testpackage // Tests the unexported input and cgroup steps.

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// container starts a process and lists it in a cgroup below a fake root. The
// listing stays after the process ends, so a stop also reaches the kill.
func container(t *testing.T, script string) (string, *exec.Cmd) {
	t.Helper()

	//nolint:gosec // Fixed test scripts.
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", script)

	ready, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	_, err = bufio.NewReader(ready).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	group := filepath.Join(root, "default", "job")

	err = os.MkdirAll(group, 0o700)
	if err == nil {
		pid := []byte(strconv.Itoa(cmd.Process.Pid) + "\n")
		err = os.WriteFile(filepath.Join(group, "cgroup.procs"), pid, private)
	}

	if err != nil {
		t.Fatal(err)
	}

	return root, cmd
}

func TestStopContainersTerminatesThenKills(t *testing.T) {
	t.Parallel()

	root, cmd := container(t, "echo ready; exec sleep 60")
	start := time.Now()

	StopContainers(root)

	took := time.Since(start)
	_ = cmd.Wait()

	status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok || status.Signal() != syscall.SIGTERM {
		t.Fatal("expected TERM, got", cmd.ProcessState)
	}

	//nolint:gosec // Inside the test's own folder.
	killed, err := os.ReadFile(filepath.Join(root, "default", "cgroup.kill"))
	if err != nil || string(killed) != "1" {
		t.Fatalf("leftover cgroup wasn't killed: %q, %v", killed, err)
	}

	// The wait is bounded even though the listing never empties.
	if took < termGrace || took > termGrace+killWait+time.Second {
		t.Fatal("stop took", took)
	}
}

func TestStopContainersSparesRootCgroup(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	pid := []byte(strconv.Itoa(os.Getpid()))

	err := os.WriteFile(filepath.Join(root, "cgroup.procs"), pid, private)
	if err != nil {
		t.Fatal(err)
	}

	if found := members(root); len(found) != 0 {
		t.Fatal("listed the root cgroup's processes", found)
	}

	StopContainers(root) // It would end this test if it signaled the root cgroup.
}

type closed chan struct{}

func (c closed) Close() error {
	close(c)

	return nil
}

// fakeCtr puts a ctr on PATH that finds the process once the returned file
// exists.
func fakeCtr(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	script := "#!/bin/sh\necho \"$@\" >>" + filepath.Join(dir, "calls") + "\ntest -e " + started

	//nolint:gosec // The fake must be executable.
	err := os.WriteFile(filepath.Join(dir, "ctr"), []byte(script), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	return started
}

//nolint:paralleltest // Sets PATH.
func TestCloseInputWaitsForStart(t *testing.T) {
	started := fakeCtr(t)
	input := make(closed)

	var req rpc.Request

	req.ID = "one"

	go closeInput(input, req, false, make(chan struct{}))

	select {
	case <-input:
		t.Fatal("closed before the command started")
	case <-time.After(4 * startPoll):
	}

	err := os.WriteFile(started, nil, private)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-input:
	case <-time.After(10 * time.Second):
		t.Fatal("not closed after the command started")
	}

	calls, err := os.ReadFile(filepath.Join(filepath.Dir(started), "calls"))
	if err != nil {
		t.Fatal(err)
	}

	line, _, _ := strings.Cut(string(calls), "\n")
	if line != "tasks kill --signal SIGCONT --exec-id one job" {
		t.Fatalf("unexpected probe %q", line)
	}
}

// A command that ends before it can be signaled must not leave a waiter.
//
//nolint:paralleltest // Sets PATH.
func TestCloseInputAfterExit(t *testing.T) {
	fakeCtr(t)

	done, input := make(chan struct{}), make(closed)
	close(done)

	var req rpc.Request

	closeInput(input, req, true, done)

	select {
	case <-input:
	default:
		t.Fatal("input left open")
	}
}
