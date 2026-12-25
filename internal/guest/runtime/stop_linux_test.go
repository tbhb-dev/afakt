// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Tests the unexported cgroup steps.

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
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

	const grace = 200 * time.Millisecond

	stopped := StopContainers(root, grace)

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

	// A save must not go on while the listing still has a process.
	if !errors.Is(stopped, errSurvived) {
		t.Error("a listed process is no error:", stopped)
	}

	// The wait is bounded even though the listing never empties.
	if took < grace || took > grace+killWait+time.Second {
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

	// It would end this test if it signaled the root cgroup.
	err = StopContainers(root, time.Second)
	if err != nil {
		t.Error(err)
	}
}
