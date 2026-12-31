// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

const (
	roleKey = "AFAKT_TEST_CHILD"
	sleeper = "sleep"    // Waits until something ends it.
	parent  = "parent"   // Starts a sleeper, and prints its ID.
	detach  = "detacher" // Starts a detached sleeper, and prints its ID or why it can't.
	denied  = "denied"   // A job on Windows forbids a detached start.
	catcher = "catcher"  // Says when it waits for an interrupt, and ends when one arrives.
	waiting = "waiting"
)

// TestMain is also the child.
func TestMain(m *testing.M) {
	role := os.Getenv(roleKey)
	if role == "" {
		os.Exit(m.Run())
	}

	switch role {
	case parent:
		startSleeper()
	case detach:
		startDetached()
	case catcher:
		catchInterrupt()

		return
	}

	// An empty select would end at once: Go calls it a deadlock.
	time.Sleep(time.Hour)
}

func startSleeper() {
	child := itself(context.Background(), sleeper) // It has to outlive this one.

	if child.Start() == nil {
		fmt.Println(child.Process.Pid)
	}
}

func startDetached() {
	// Wait for the input to close: the test may have to put this process in a job.
	_, _ = io.ReadAll(os.Stdin)

	child := itself(context.Background(), sleeper) // It has to outlive this one.

	process.Detach(child)

	if errors.Is(child.Start(), os.ErrPermission) {
		fmt.Println(denied)
	} else if child.Process != nil {
		fmt.Println(child.Process.Pid)
	}
}

func catchInterrupt() {
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, os.Interrupt)
	fmt.Println(waiting)
	<-caught
}

// An interrupt reaches a child that catches it, which then ends by itself.
func TestInterrupt(t *testing.T) {
	t.Parallel()

	child := itself(t.Context(), catcher)
	process.Interruptible(child)

	output, err := child.StdoutPipe()
	check(t, err)
	check(t, child.Start())

	line, err := bufio.NewReader(output).ReadString('\n')
	if strings.TrimSpace(line) != waiting {
		t.Fatalf("the child said %q: %v", line, err)
	}

	check(t, process.Interrupt(t.Context(), child.Process))

	// The end of the test's context would kill a child that didn't get it.
	err = child.Wait()
	if err != nil {
		t.Errorf("the interrupted child: %v", err)
	}
}

// itself returns this test's own program, as a child with a role.
func itself(ctx context.Context, role string) *exec.Cmd {
	//nolint:gosec // The path is this test, started as its child.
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

// ended returns a context that's over, as callers often have it when they end a process.
func ended(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	return ctx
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

		_, err = process.Identity(ended(t), pid)
	}
}

func TestIdentityAndTerminate(t *testing.T) {
	t.Parallel()

	child := command(t, sleeper)
	check(t, child.Start())

	first, err := process.Identity(ended(t), child.Process.Pid)
	check(t, err)

	again, _ := process.Identity(ended(t), child.Process.Pid)

	other, _ := process.Identity(ended(t), os.Getpid())
	if again != first || other == "" || other == first {
		t.Errorf("identities %q, then %q; this process has %q", first, again, other)
	}

	// An ID that can't be looked up is a failure, and not a process that's gone.
	for _, pid := range []int{0, -1} {
		_, err = process.Identity(ended(t), pid)
		if !errors.Is(err, os.ErrInvalid) || errors.Is(err, process.ErrGone) {
			t.Errorf("process %d gave %v; want os.ErrInvalid", pid, err)
		}
	}

	check(t, process.Terminate(ended(t), child.Process))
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
		err := process.KillGroup(ended(t), pid)
		if !errors.Is(err, os.ErrInvalid) {
			t.Errorf("KillGroup(%d) = %v; want os.ErrInvalid", pid, err)
		}
	}
}

// The group's leader has ended, and nobody has collected it yet. In the second case, a child of it
// still runs.
func TestKillGroupEnded(t *testing.T) {
	t.Parallel()

	if !process.Groups() {
		t.Skip("this system can't end a process group")
	}

	for _, script := range []string{"echo 0", "sleep 60 >&- & echo $!"} {
		leader := exec.CommandContext(t.Context(), "/bin/sh")
		leader.Stdin = strings.NewReader(script)
		process.Group(leader)

		output, err := leader.StdoutPipe()
		check(t, err)
		check(t, leader.Start())

		answer, err := io.ReadAll(output)
		check(t, err)

		child, err := strconv.Atoi(strings.TrimSpace(string(answer)))
		check(t, err)
		waitGone(t, leader.Process.Pid)
		check(t, process.KillGroup(t.Context(), leader.Process.Pid))

		if child != 0 {
			waitGone(t, child)
		}

		_ = leader.Wait()
	}
}

func TestDetach(t *testing.T) {
	t.Parallel()

	if !process.Groups() {
		t.Skip("this system has no process groups")
	}

	for _, prepare := range [][]func(*exec.Cmd){
		{process.Detach},
		{process.Detach, process.Group},
		{process.Group, process.Detach},
	} {
		child := command(t, sleeper)
		for _, apply := range prepare {
			apply(child)
		}

		check(t, child.Start())
		// This ends the child only if it leads its own group.
		check(t, process.KillGroup(ended(t), child.Process.Pid))
		waitGone(t, child.Process.Pid)
	}
}

func TestGroup(t *testing.T) {
	t.Parallel()

	if !process.Groups() {
		child := command(t, sleeper)
		process.Group(child)
		check(t, child.Start())
		check(t, child.Cancel()) // Still Go's own, which ends the child alone.
		waitGone(t, child.Process.Pid)

		return
	}

	child := command(t, parent)
	process.Group(child)

	output, err := child.StdoutPipe()
	check(t, err)
	check(t, child.Start())

	answer, _ := bufio.NewReader(output).ReadString('\n')
	grandchild, err := strconv.Atoi(strings.TrimSpace(answer))
	check(t, err)
	check(t, child.Cancel())
	waitGone(t, grandchild)

	_ = child.Wait()
	check(t, process.KillGroup(ended(t), child.Process.Pid))
}
