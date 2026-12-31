// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package databasetest

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/ownership"
)

// holderEnv names the database whose lock a child process takes.
const holderEnv, holding = "AFAKT_TEST_SERVER_LOCK", "locked\n"

// A database has noticedIn to see a death, and the next look comes after pause.
const noticedIn, pause = 10 * time.Second, 10 * time.Millisecond

// LockServer takes the server's lock on the named database, which can be a folder.
type LockServer func(ctx context.Context, database string) (ownership.Acquired, error)

// HoldServerLock is the whole of a test named TestServerLockHolder, which
// [ServerLock] runs in a child process. In a normal run it does nothing.
func HoldServerLock(t *testing.T, lock LockServer) {
	t.Helper()

	database := os.Getenv(holderEnv)
	if database == "" {
		return
	}

	held, err := lock(t.Context(), database)
	must(t, err)

	_, err = os.Stdout.WriteString(holding)
	must(t, err)

	// The parent kills this process. Its own end closes the input.
	_, _ = io.Copy(io.Discard, os.Stdin)

	must(t, held.Release())
}

// ServerLock checks that one holder at a time has a database, and that the lock
// is free again after a release or the holder's death.
func ServerLock(t *testing.T, lock LockServer, database string) {
	t.Helper()

	first, err := lock(t.Context(), database)
	must(t, err)

	_, err = lock(t.Context(), database)
	wantError(t, err, ownership.ErrServerRunning)

	stopped, stop := context.WithCancel(t.Context())
	stop()
	must(t, first.Held(stopped))
	must(t, first.Held(t.Context()))

	must(t, first.Release())
	must(t, first.Release())
	wantError(t, first.Held(t.Context()), ownership.ErrServerLockLost)

	kill := holdInChild(t, database)

	_, err = lock(t.Context(), database)
	wantError(t, err, ownership.ErrServerRunning)
	kill()

	// A database learns of a death a moment after it happens.
	next, err := lock(t.Context(), database)
	for end := time.Now().Add(noticedIn); errors.Is(err, ownership.ErrServerRunning) && time.Now().Before(end); {
		time.Sleep(pause)

		next, err = lock(t.Context(), database)
	}

	must(t, err)
	must(t, next.Release())
}

// holdInChild returns once a child process holds the lock, with what kills it.
func holdInChild(t *testing.T, database string) func() {
	t.Helper()

	return startChild(t, "TestServerLockHolder", holderEnv+"="+database, holding)
}

// startChild runs one test of this program in a child process, and returns once
// it prints ready, with what kills it.
func startChild(t *testing.T, test, variable, ready string) func() {
	t.Helper()

	child := Child(t, test, variable)

	_, err := child.StdinPipe()
	must(t, err)

	output, err := child.StdoutPipe()
	must(t, err)
	must(t, child.Start())

	line, err := bufio.NewReader(output).ReadString('\n')
	if line != ready {
		t.Fatalf("the child said %q: %v", line, err)
	}

	return func() {
		must(t, child.Process.Kill())

		_ = child.Wait() // It reports the kill.
	}
}

// Child returns a process that runs one test of this program, with variable as
// its whole environment. The caller starts it, and the test's end kills it.
func Child(t *testing.T, test, variable string) *exec.Cmd {
	t.Helper()

	self, err := os.Executable()
	must(t, err)

	child := new(exec.Cmd)
	child.Path, child.Args = self, []string{self, "-test.run=^" + test + "$"}
	// Without the rest of the environment, Bazel's test wrapper adds no process.
	child.Env = []string{variable}

	t.Cleanup(func() {
		if child.Process == nil {
			return
		}

		// Both fail if somebody has waited for the process already.
		_ = child.Process.Kill()
		_ = child.Wait()
	})

	return child
}

func wantError(t *testing.T, got, want error) {
	t.Helper()

	if !errors.Is(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
