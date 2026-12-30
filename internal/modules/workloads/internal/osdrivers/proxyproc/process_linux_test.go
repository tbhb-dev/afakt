// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

const fixture = "AFAKT_TEST_PROXY_PARENT_DEATH"

func TestKillWithParent(t *testing.T) {
	if os.Getenv(fixture) == "parent" {
		runParent(t)

		return
	}

	t.Parallel()

	// Real subprocesses and pipe I/O need an external deadline.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	defer func() { _ = writer.Close() }()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	// #nosec G204 -- The subprocess is this compiled test.
	parent := exec.CommandContext(ctx, self, "-test.run=^TestKillWithParent$")
	parent.Env, parent.Stdin = []string{fixture + "=parent"}, reader

	output, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = output.Close() }()

	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = parent.Process.Kill()
		_ = parent.Wait()
	}()

	verifyChildEnds(ctx, t, output, parent.Process)
}

func verifyChildEnds(ctx context.Context, t *testing.T, output io.ReadCloser, parent *os.Process) {
	t.Helper()

	stop := context.AfterFunc(ctx, func() { _ = output.Close() })
	defer stop()

	lines := bufio.NewReader(output)
	if line, err := lines.ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatal("the child did not start")
	}

	err := parent.Kill()
	if err != nil {
		t.Fatal(err)
	}

	// The child still has an open input and no control socket. Only the
	// parent-death signal ends it and closes its copy of the output.
	if _, err := io.Copy(io.Discard, lines); err != nil || ctx.Err() != nil {
		t.Fatal("the child survived its parent's death")
	}
}

func runParent(t *testing.T) {
	t.Helper()
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	child := exec.CommandContext(t.Context(), "/bin/cat")
	child.Stdin, child.Stdout = os.Stdin, os.Stdout
	proxyproc.KillWithParent(child)

	err := child.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Wait() }()

	if _, err := fmt.Fprintln(os.Stdout, "ready"); err != nil {
		t.Fatal(err)
	}
}
