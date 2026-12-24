// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/process"
)

const (
	roleKey = "AFAKT_TEST_CHILD"
	sleeper = "sleep"    // Waits until something ends it.
	parent  = "parent"   // Starts a sleeper, and prints its ID or why it can't.
	detach  = "detacher" // The same, with the sleeper detached.
	denied  = "denied"   // The job forbids a detached start.
)

// TestMain is also the child.
func TestMain(m *testing.M) {
	role := os.Getenv(roleKey)
	if role == "" {
		os.Exit(m.Run())
	}

	if role != sleeper {
		startSleeper(role == detach)
	}

	// An empty select would end at once: Go calls it a deadlock.
	time.Sleep(time.Hour)
}

func startSleeper(detached bool) {
	// Wait for the input to close: the test may have to put this process in a job.
	_, _ = io.ReadAll(os.Stdin)

	//nolint:gosec,noctx // This test's own program, which has to outlive this one.
	child := exec.Command(os.Args[0])
	child.Env = []string{roleKey + "=" + sleeper}

	if detached {
		process.Detach(child)
	}

	if errors.Is(child.Start(), os.ErrPermission) {
		fmt.Println(denied)
	} else if child.Process != nil {
		fmt.Println(child.Process.Pid)
	}
}

func command(t *testing.T, role string) *exec.Cmd {
	t.Helper()

	//nolint:gosec // This test's own program.
	child := exec.CommandContext(t.Context(), os.Args[0])
	child.Env = []string{roleKey + "=" + role}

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

// waitGone fails the test unless the process is soon gone.
func waitGone(t *testing.T, pid int) {
	t.Helper()

	var err error

	for end := time.Now().Add(10 * time.Second); !errors.Is(err, process.ErrGone); {
		if time.Now().After(end) {
			t.Fatalf("process %d isn't gone: %v", pid, err)
		}

		time.Sleep(10 * time.Millisecond)

		_, err = process.Identity(pid)
	}
}

func TestIdentityAndTerminate(t *testing.T) {
	t.Parallel()

	child := command(t, sleeper)
	check(t, child.Start())

	first, err := process.Identity(child.Process.Pid)
	check(t, err)

	again, _ := process.Identity(child.Process.Pid)

	other, _ := process.Identity(os.Getpid())
	if again != first || other == "" || other == first {
		t.Errorf("identities %q, then %q; this process has %q", first, again, other)
	}

	// An ID that can't be looked up is a failure, and not a process that's gone.
	_, err = process.Identity(0)
	if err == nil || errors.Is(err, process.ErrGone) {
		t.Errorf("process 0 gave %v; want a failure other than gone", err)
	}

	check(t, process.Terminate(child.Process))
	// Gone before this process, its parent, collects it, and after.
	waitGone(t, child.Process.Pid)

	_ = child.Wait()

	waitGone(t, child.Process.Pid)
}

func TestKillGroupInvalidPID(t *testing.T) {
	t.Parallel()

	pids := []int{-100, -1, 0, 1}
	if int64(math.MaxInt) > math.MaxInt32 {
		pids = append(pids, int(int64(math.MaxInt32)+1))
	}

	for _, pid := range pids {
		err := process.KillGroup(pid)
		if !errors.Is(err, os.ErrInvalid) {
			t.Errorf("KillGroup(%d) = %v; want os.ErrInvalid", pid, err)
		}
	}
}

func TestCheckPeer(t *testing.T) {
	t.Parallel()

	const uid = 7

	// Any open file will do for a lookup that doesn't look.
	conn, err := os.Open(os.DevNull)
	check(t, err)

	expect := func(peer int, unknown, want error) {
		t.Helper()

		err := process.CheckPeer(conn, uid, func(uintptr) (int, error) { return peer, unknown })
		if !errors.Is(err, want) {
			t.Errorf("user %d, %v: got %v, want %v", peer, unknown, err, want)
		}
	}

	expect(uid, nil, nil)
	expect(uid+1, nil, os.ErrPermission)
	expect(uid, io.ErrUnexpectedEOF, io.ErrUnexpectedEOF)
	check(t, conn.Close())

	if process.CheckPeer(new(net.UnixConn), 0, process.PeerUID) == nil {
		t.Error("a missing connection has a user")
	}
}
