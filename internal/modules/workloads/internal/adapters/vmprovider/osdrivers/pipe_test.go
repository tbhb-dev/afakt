// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers_test

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// pipeVariable has, in the child of the test, the number of its pipe.
const pipeVariable = "AFAKT_TEST_PIPE"

// TestMain is also the program that gets the pipe: it answers the first line that
// comes over it, and says when the pipe has ended. And it's the program of the
// tests of each system's host.
func TestMain(m *testing.M) {
	if code, acted := actAsHost(); acted {
		os.Exit(code)
	}

	number, err := strconv.ParseUint(os.Getenv(pipeVariable), 10, 64)
	if err != nil {
		os.Exit(m.Run())
	}

	pipe := bufio.NewReader(osdrivers.InheritedPipe(uintptr(number)))

	line, err := pipe.ReadString('\n')
	if err != nil {
		os.Exit(1)
	}

	_, _ = os.Stdout.WriteString("got " + line)
	_, _ = io.Copy(io.Discard, pipe)
	_, _ = os.Stdout.WriteString("the writer has gone\n")

	os.Exit(0)
}

// The program that a worker starts reads what the worker writes into the pipe, and
// learns of the pipe's end, on each system.
func TestSharePipe(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	lock := ownerLock(t)

	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = write.Close() }()

	child := childFor(t, osdrivers.PipeNumber(read))

	// As the supervisor gets them: the lock first.
	lock.ShareWith(child)
	osdrivers.SharePipe(child, read)

	output, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = child.Start()
	if err != nil {
		t.Fatal(err)
	}

	// A child that hangs ends with the test's time.
	defer context.AfterFunc(ctx, func() { _ = child.Process.Kill() })()

	_ = read.Close()

	_, err = write.WriteString("a document\n")
	if err != nil {
		t.Fatal(err)
	}

	said := bufio.NewReader(output)
	for _, want := range []string{"got a document\n", "the writer has gone\n"} {
		got, err := said.ReadString('\n')
		if err != nil || got != want {
			t.Fatalf("the child said %q, %v, want %q", got, err, want)
		}

		// The pipe stays open and silent after the document, until the worker ends.
		_ = write.Close()
	}

	err = child.Wait()
	if err != nil {
		t.Fatal(err)
	}
}

// childFor is this test's own program, told the number of its pipe.
func childFor(t *testing.T, number uintptr) *exec.Cmd {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	// Not exec.Command, which the linter refuses for a path in a variable.
	child := new(exec.Cmd)
	child.Path, child.Args, child.Stderr = self, []string{self}, os.Stderr

	child.Env = append(os.Environ(), pipeVariable+"="+strconv.FormatUint(uint64(number), 10))

	return child
}

// ownerLock takes the lock of a folder, which a supervisor gets before its pipe.
func ownerLock(t *testing.T) *files.Lock {
	t.Helper()

	lockFile := filepath.Join(t.TempDir(), "owner")

	err := os.WriteFile(lockFile, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := files.TryLock(lockFile, files.Exclusive)
	if err != nil || lock == nil {
		t.Fatal(err)

		return new(files.Lock) // For the nil analyzer.
	}

	t.Cleanup(func() { _ = lock.Unlock() })

	return lock
}
