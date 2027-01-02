// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package osdrivers_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
)

func TestCheckWorkloads(t *testing.T) {
	t.Parallel()

	err := osdrivers.CheckWorkloads()
	if err != nil {
		t.Fatalf("CheckWorkloads() = %v; want nil", err)
	}
}

const (
	lifeReader     = "AFAKT_TEST_LIFE_READER"
	lifeMessage    = "from the worker\n"
	childRead      = 2
	childRefused   = 3
	standInTimeout = 15 * time.Second
)

// actAsHost stands in for a supervisor with the variable set: it copies what it
// reads from the worker's pipe, or starts a child that tries to read it. It
// returns the exit code, and whether it did.
func actAsHost() (int, bool) {
	switch os.Getenv(lifeReader) {
	case "1":
		return copyLife(), true
	case "spawn":
		return spawnAndCopyLife(), true
	case "child":
		return tryReadLife(), true
	default:
		return 0, false
	}
}

func copyLife() int {
	life := osdrivers.Life()
	defer func() { _ = life.Close() }()

	_, err := io.Copy(os.Stdout, life)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "copy life: %v\n", err)

		return 1
	}

	return 0
}

func spawnAndCopyLife() int {
	life := osdrivers.Life()
	defer func() { _ = life.Close() }()

	problem := runChild()
	if problem != "" {
		_, _ = fmt.Fprintln(os.Stderr, problem)

		return 1
	}

	_, err := io.Copy(os.Stdout, life)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "copy life: %v\n", err)

		return 1
	}

	return 0
}

func runWithTimeout(ctx context.Context, command *exec.Cmd) error {
	err := command.Start()
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}

	defer context.AfterFunc(ctx, func() { _ = command.Process.Kill() })()

	err = command.Wait()
	if err != nil {
		return fmt.Errorf("wait: %w", err)
	}

	return nil
}

func runChild() string {
	ctx, cancel := context.WithTimeout(context.Background(), standInTimeout)
	defer cancel()

	self, err := os.Executable()
	if err != nil {
		return fmt.Sprintf("executable: %v", err)
	}

	child := new(exec.Cmd)
	child.Path, child.Args, child.Stderr = self, []string{self}, os.Stderr

	child.Env = append(os.Environ(), lifeReader+"=child")

	err = runWithTimeout(ctx, child)
	if ctx.Err() != nil {
		return fmt.Sprintf("timed out waiting for child after %s: %v", standInTimeout, err)
	}

	return checkChildExit(err)
}

func checkChildExit(err error) string {
	if err == nil {
		return fmt.Sprintf("child exited 0; want %d", childRefused)
	}

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return fmt.Sprintf("waiting for child: %v", err)
	}

	code := exitErr.ExitCode()
	if code == childRefused {
		return ""
	}

	if code == childRead {
		return fmt.Sprintf("child exited %d (read the worker's pipe); want %d", code, childRefused)
	}

	return fmt.Sprintf("child exited %d (%v); want %d", code, err, childRefused)
}

func tryReadLife() int {
	life := osdrivers.Life()

	descriptor := int(life.Fd())

	err := unix.SetNonblock(descriptor, true)
	if err != nil {
		runtime.KeepAlive(life)

		return childRefused
	}

	// Descriptor 4 is not inherited from the supervisor, so the child's own
	// runtime can reuse it (for example, Linux keeps cgroup cpu.max open there).
	// One non-blocking read avoids blocking on a silent runtime descriptor and
	// checks whether the bytes actually came from the worker's pipe.
	var sample [len(lifeMessage)]byte

	bytesRead, err := unix.Read(descriptor, sample[:])

	runtime.KeepAlive(life)

	if err == nil && bytesRead > 0 && string(sample[:bytesRead]) == lifeMessage {
		return childRead
	}

	return childRefused
}

func checkLifeHost(t *testing.T, mode string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), standInTimeout)
	defer cancel()

	life, lifeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = life.Close()
		_ = lifeEnd.Close()
	})

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	lock, err := os.Open(os.DevNull) // Where the owner lock is.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = lock.Close() })

	var stdout, stderr bytes.Buffer

	command := new(exec.Cmd)
	command.Path, command.Args = self, []string{self}
	command.Stdout, command.Stderr = &stdout, &stderr

	command.Env = append(os.Environ(), lifeReader+"="+mode)
	command.ExtraFiles = []*os.File{lock}

	osdrivers.ShareLife(command, life)

	_, err = lifeEnd.WriteString(lifeMessage)
	if err == nil {
		err = lifeEnd.Close() // As a worker that's gone.
	}

	if err != nil {
		t.Fatal(err)
	}

	err = runWithTimeout(ctx, command)
	if ctx.Err() != nil {
		t.Fatalf(
			"timed out waiting for supervisor stand-in (%s) after %s: %v (stdout=%q stderr=%q)",
			mode, standInTimeout, err, stdout.String(), stderr.String(),
		)
	}

	if err != nil || stdout.String() != lifeMessage {
		t.Fatalf("read %q (stderr=%q) and %v", stdout.String(), stderr.String(), err)
	}
}

// A supervisor reads the worker's pipe at the descriptor after the owner lock.
func TestShareLife(t *testing.T) {
	t.Parallel()

	checkLifeHost(t, "1")

	err := osdrivers.StartError(nil)
	if err != nil {
		t.Fatal("no error became one:", err)
	}
}

// Never: a program that a supervisor starts reads from the worker's pipe.
func TestChildCannotReadLife(t *testing.T) {
	t.Parallel()

	checkLifeHost(t, "spawn")
}

func TestVMImageName(t *testing.T) {
	t.Parallel()

	for arch, want := range map[string]string{"amd64": "amd64", "arm64": "arm64"} {
		if got := osdrivers.VMImageName(arch); got != want {
			t.Errorf("VMImageName(%q) = %q; want %q", arch, got, want)
		}
	}
}
