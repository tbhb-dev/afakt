// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Test the copy before a CLI calls it.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitbundle"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	failedAtEnd = "error after last byte"
	killRefused = "kill refused"
	shellKilled = "killed"
)

type copyTestGuest struct {
	port.Guest

	start func(context.Context, workload.Command, io.Writer, io.Writer) (port.Process, error)
}

//nolint:ireturn // Guest.Start returns the process port.
func (g copyTestGuest) Start(
	ctx context.Context,
	cmd workload.Command,
	out, stderr io.Writer,
) (port.Process, error) {
	return g.start(ctx, cmd, out, stderr)
}

func copyGit(t *testing.T, folder string, args ...string) string {
	t.Helper()

	//nolint:gosec // The test fixture supplies Git's arguments.
	cmd := exec.CommandContext(
		t.Context(),
		"git",
		args...,
	)
	cmd.Dir = folder

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}

	return strings.TrimSpace(string(out))
}

//nolint:ireturn // The process provider returns the guest port.
func copyFixture(t *testing.T) (port.Guest, gitbundle.Bundle) {
	t.Helper()

	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	recording, _ := newExecGuest(t)

	src := t.TempDir()
	copyGit(t, src, "init", "-q", "--template=")

	err := os.WriteFile(filepath.Join(src, "file"), []byte("committed\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	copyGit(t, src, "add", "file")
	copyGit(t, src, "config", "user.name", "Bundle fixture")
	copyGit(t, src, "config", "user.email", "fixture@example.invalid")
	copyGit(t, src, "commit", "-qm", "fixture")

	var empty gitbundle.Bundle

	bundle, err := gitbundle.New(t.Context(), src)
	if err != nil || bundle == nil {
		t.Fatal(err)

		return recording.Guest, empty
	}

	t.Cleanup(func() { _ = bundle.Close() })

	return recording.Guest, *bundle
}

func TestSendRepository(t *testing.T) { //nolint:paralleltest // Isolate Git's environment.
	guest, bundle := copyFixture(t)
	checkCopiedRepository(t, guest, &bundle)

	data := make([]byte, bundle.Size)

	_, err := bundle.File.ReadAt(data, 0)
	if err != nil {
		t.Fatal(err)
	}

	rapid.Check(t, func(run *rapid.T) {
		checkInterruptedCopy(run, guest, &bundle, t.TempDir(), data)
	})
}

func checkCopiedRepository(t *testing.T, guest port.Guest, bundle *gitbundle.Bundle) {
	t.Helper()

	dest := t.TempDir()

	err := sendRepository(t.Context(), guest, dest, bundle)
	if err != nil {
		t.Fatal(err)
	}

	if copyGit(t, dest, "symbolic-ref", "--short", "HEAD") != gitbundle.Branch ||
		copyGit(t, dest, "rev-parse", "HEAD") != bundle.Commit ||
		copyGit(t, dest, "status", "--porcelain") != "" || copyGit(t, dest, "remote") != "" {
		t.Fatal("the copied repository differs from the bundle")
	}

	//nolint:gosec // Read a fixture in TempDir.
	body, err := os.ReadFile(filepath.Join(dest, "file"))
	if err != nil || string(body) != "committed\n" {
		t.Fatalf("checkout: %q, %v", body, err)
	}

	for _, name := range []string{"hooks", "copy.bundle"} {
		_, err := os.Stat(filepath.Join(dest, ".git", name))
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf(".git/%s: stat returned %v, want absent", name, err)
		}
	}

	copyGit(t, dest, "commit", "-qm", "work", "--allow-empty")
	t.Log(copyGit(t, dest, "log", "-2", "--format=%s"))
}

func checkInterruptedCopy(
	run *rapid.T,
	guest port.Guest,
	bundle *gitbundle.Bundle,
	folder string,
	data []byte,
) {
	run.Helper()

	cut := rapid.IntRange(0, len(data)-1).Draw(run, "cut")
	mode := rapid.SampledFrom([]string{"truncated", "read error", failedAtEnd, shellKilled}).
		Draw(run, "mode")

	var input io.Reader = bytes.NewReader(data[:cut])
	if mode == failedAtEnd || mode == shellKilled {
		input = bytes.NewReader(data)
	}

	if mode == "read error" || mode == failedAtEnd {
		input = io.MultiReader(input, iotest.ErrReader(io.ErrUnexpectedEOF))
	}

	if mode == shellKilled {
		host := guest
		guest = copyTestGuest{
			Guest: host,
			start: func(ctx context.Context, cmd workload.Command, out, stderr io.Writer) (port.Process, error) {
				// Stop this shell after checkout, before it can publish the ref.
				const checkout = "\ngit read-tree --reset -u \"$3\"\n"

				killed := checkout + "kill -KILL \"$$\"\n"
				cmd.Args[2] = strings.Replace(cmd.Args[2], checkout, killed, 1)

				return host.Start(ctx, cmd, out, stderr)
			},
		}
	}

	ctx, cancel := context.WithTimeout(run.Context(), 3*time.Second)
	defer cancel()

	err := sendRepositoryInput(ctx, guest, folder, bundle.Format, bundle.Commit, input)
	if err == nil || ctx.Err() != nil {
		run.Fatalf("copy must fail before the test deadline, got %v", err)
	}

	ref := filepath.Join(folder, ".git", "refs", "heads", gitbundle.Branch)

	_, err = os.Stat(ref)
	if !errors.Is(err, os.ErrNotExist) {
		run.Fatalf("copy ref must be absent, stat returned %v", err)
	}
}

type copyTestProcess struct {
	port.Process

	done   <-chan struct{}
	blocks bool
	closed atomic.Bool
}

func (p *copyTestProcess) Stdin() io.WriteCloser { return p }

func (p *copyTestProcess) Write(data []byte) (int, error) {
	if p.blocks {
		<-p.done

		return 0, io.ErrClosedPipe
	}

	return len(data), nil
}

func (p *copyTestProcess) Close() error {
	p.closed.Store(true)

	return nil
}

func (*copyTestProcess) Signal(workload.Signal) error { return workload.ErrUnsupported }

func (p *copyTestProcess) Wait() (workload.Exit, error) {
	<-p.done

	return workload.Exit{}, context.Canceled
}

func TestSendRepositoryLimit(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"start", "input", "wait", "cancel", killRefused} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { checkCopyLimit(t, mode) })
		})
	}
}

func checkCopyLimit(t *testing.T, mode string) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	proc := new(copyTestProcess)
	proc.blocks = mode == "input"

	guest := copyTestGuest{
		Guest: nil,
		start: func(ctx context.Context, _ workload.Command, _, _ io.Writer) (port.Process, error) {
			if mode == "start" {
				<-ctx.Done()

				return nil, errors.Join(ctx.Err())
			}

			proc.done = ctx.Done()

			return proc, nil
		},
	}

	var input io.Reader = strings.NewReader("bundle")

	wantErr, wantTime := context.DeadlineExceeded, repositoryLimit

	switch mode {
	case "cancel":
		timer := time.AfterFunc(time.Second, cancel)
		defer timer.Stop()

		wantErr, wantTime = context.Canceled, time.Second
	case killRefused:
		input = io.MultiReader(input, iotest.ErrReader(io.ErrUnexpectedEOF))
		wantErr, wantTime = io.ErrUnexpectedEOF, 0
	}

	start := time.Now()
	err := sendRepositoryInput(ctx, guest, workspaceDir, "sha1", "commit", input)
	elapsed := time.Since(start)
	closedEarly := mode == killRefused && proc.closed.Load()

	if !errors.Is(err, wantErr) || elapsed != wantTime || closedEarly {
		t.Fatalf(
			"copy returned %v after %s, closed after refused kill: %t",
			err,
			elapsed,
			closedEarly,
		)
	}
}

func TestSendRepositoryError(t *testing.T) {
	guest, bundle := copyFixture(t)
	cut := io.NewSectionReader(bundle.File, 0, bundle.Size-1)

	err := sendRepositoryInput(t.Context(), guest, t.TempDir(), bundle.Format, bundle.Commit, cut)
	if err == nil || !strings.Contains(err.Error(), "early EOF") {
		t.Fatalf("cut bundle: %v", err)
	}

	t.Setenv("PATH", t.TempDir())

	err = sendRepository(t.Context(), guest, t.TempDir(), &bundle)
	if err == nil || !strings.Contains(err.Error(), "--repo needs an image with sh and git") {
		t.Fatalf("missing Git: %v", err)
	}

	tail := new(repositoryTail)
	_, _ = io.WriteString(tail, strings.Repeat("x", 1<<20))
	_, _ = io.WriteString(tail, "\x1b[31m\u202e\nreason\n")

	quoted := tail.quoted()

	if !strings.HasSuffix(quoted, `\x1b[31m\u202e\nreason"`) ||
		len(quoted) > repositoryErrorSize+16 {
		t.Fatalf("unsafe or excessive guest diagnostic: %q", quoted)
	}
}
