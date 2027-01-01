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
	roleKey     = "AFAKT_TEST_CHILD"
	sleeper     = "sleep"       // Waits until something ends it.
	parent      = "parent"      // Starts a sleeper, and prints its ID.
	grandparent = "grandparent" // Starts a parent, so the sleeper is its child's child.
	leaver      = "leaver"      // Starts a sleeper, prints its ID, and ends.
	starter     = "starter"     // Starts a grandparent's group, and ends when its input does.
	detach      = "detacher"    // Starts a detached sleeper, and prints its ID or why it can't.
	denied      = "denied"      // A job on Windows forbids a detached start.
	catcher     = "catcher"     // Says when it waits for an interrupt, and ends when one arrives.
	waiting     = "waiting"
	awake       = "awake" // Says that its main runs, and waits.
	linked      = "link"  // A program in a chain of them, as link says.
)

// TestMain is also the child.
func TestMain(m *testing.M) {
	role := os.Getenv(roleKey)
	if role == "" {
		os.Exit(m.Run())
	}

	switch role {
	case awake:
		fmt.Println(awake)
	case linked:
		link()

		return
	case parent:
		startSleeper()
	case grandparent:
		startParent()
	case leaver:
		startSleeper()
		os.Exit(0)
	case starter:
		startGroup()
		os.Exit(0)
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

func startParent() {
	child := itself(context.Background(), parent)
	child.Stdout = os.Stdout // The test reads what the parent prints.

	if child.Start() != nil {
		os.Exit(1)
	}
}

func startGroup() {
	child := itself(context.Background(), grandparent)
	process.Group(child)

	output, err := child.StdoutPipe()
	if err != nil || process.Start(child) != nil {
		os.Exit(1)
	}

	answer, _ := bufio.NewReader(output).ReadString('\n')
	fmt.Print(answer)

	_, _ = io.ReadAll(os.Stdin)
}

func startDetached() {
	// Wait for the input to close: the test may have to put this process in a job.
	_, _ = io.ReadAll(os.Stdin)

	child := itself(context.Background(), sleeper) // It has to outlive this one.

	process.Detach(child)

	if errors.Is(process.Start(child), os.ErrPermission) {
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

// readPID reads the ID that a child prints, and ends that process after the test if
// it's still the same one.
func readPID(ctx context.Context, t *testing.T, output io.Reader) int {
	t.Helper()

	answer, _ := bufio.NewReader(output).ReadString('\n')

	pid, err := strconv.Atoi(strings.TrimSpace(answer))
	check(t, err)

	identity, err := process.Identity(ctx, pid)
	check(t, err)

	t.Cleanup(func() {
		now, _ := process.Identity(ctx, pid)

		left, err := os.FindProcess(pid)
		if now == identity && err == nil {
			_ = left.Kill()
		}
	})

	return pid
}

// startGrouped starts the child with a group, and returns it with the ID that it prints.
func startGrouped(ctx context.Context, t *testing.T, role string) (*exec.Cmd, int) {
	t.Helper()

	child := itself(ctx, role)
	process.Group(child)

	output, err := child.StdoutPipe()
	check(t, err)
	check(t, process.Start(child))

	// The test's context ends first, which kills the process.
	t.Cleanup(func() { _ = child.Wait() })

	return child, readPID(ctx, t, output)
}

// A cancel and KillGroup end what a command's child started, too.
func TestGroupEndsGrandchild(t *testing.T) {
	t.Parallel()

	for _, cancels := range []bool{true, false} {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		child, grandchild := startGrouped(ctx, t, grandparent)

		if cancels {
			cancel()
		} else {
			check(t, process.KillGroup(ended(t), child.Process.Pid))
		}

		waitGone(t, grandchild)
		waitGone(t, child.Process.Pid)

		_ = child.Wait()

		check(t, process.KillGroup(ended(t), child.Process.Pid))
	}
}

// What a command started runs on after it, until KillGroup.
func TestKillGroupAfterCommand(t *testing.T) {
	t.Parallel()

	child, left := startGrouped(t.Context(), t, leaver)
	check(t, child.Wait())

	_, err := process.Identity(t.Context(), left)
	check(t, err)
	check(t, process.KillGroup(t.Context(), child.Process.Pid))
	waitGone(t, left)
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

func TestDetach(t *testing.T) {
	t.Parallel()

	for _, prepare := range [][]func(*exec.Cmd){
		{process.Detach},
		{process.Detach, process.Group},
		{process.Group, process.Detach},
	} {
		child := command(t, sleeper)
		for _, apply := range prepare {
			apply(child)
		}

		err := process.Start(child)
		// A job around this test on Windows can forbid a detached start.
		if len(prepare) == 1 && errors.Is(err, os.ErrPermission) {
			continue
		}

		check(t, err)
		// This ends the child only if it leads its own group.
		check(t, process.KillGroup(ended(t), child.Process.Pid))
		waitGone(t, child.Process.Pid)
	}
}
