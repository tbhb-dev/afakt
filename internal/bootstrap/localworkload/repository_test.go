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
	"slices"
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

	for _, mode := range []string{"start", "input", "wait", stepCancel, killRefused} {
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
	case stepCancel:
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

const (
	stepBundle, stepStderr, stepLaunch = "bundle", "stderr", "launch"
	stepCopy, stepCancel, testWLID     = "copy", "cancel", "wl-test"
	killFilesLeft, killOther           = "files-left", "other"
)

var (
	errRepoStep   = errors.New("step failed")
	errRepoLocked = errors.New("still locked")
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errRepoStep }

type killGuest struct {
	port.Guest

	killed atomic.Bool
	alive  bool
	err    error
}

func (g *killGuest) Kill(ctx context.Context) error {
	g.killed.Store(true)
	g.alive = ctx.Err() == nil

	return g.err
}

type repoCase struct {
	failStep, killMode, dir string
	subCount                int
	order                   []string
	stderr                  bytes.Buffer
	bundle                  *gitbundle.Bundle
	guest                   killGuest
	cancel                  context.CancelFunc
}

func killErrFor(mode string) error {
	return map[string]error{killFilesLeft: workload.ErrFilesLeft, killOther: errRepoLocked}[mode]
}

func (tc *repoCase) makeBundle(context.Context, string) (*gitbundle.Bundle, error) {
	tc.order = append(tc.order, stepBundle)
	if tc.failStep == stepBundle {
		return nil, errRepoStep
	}

	subs := make([]string, tc.subCount)
	for i := range subs {
		subs[i] = "sub\x1b[31m" + string(rune('a'+i))
	}

	file, err := os.CreateTemp(tc.dir, "bundle-*")
	if err != nil {
		return nil, errors.Join(err)
	}

	tc.bundle = &gitbundle.Bundle{
		File: file, Size: 50_900_000, Source: "abc123", Commit: "def456",
		Format: "sha1", Submodules: subs,
	}

	return tc.bundle, nil
}

func (tc *repoCase) send(
	ctx context.Context, _ port.Guest, dir string, got *gitbundle.Bundle,
) error {
	tc.order = append(tc.order, "send")
	if dir != workspaceDir || got != tc.bundle {
		return errRepoLocked
	}

	switch tc.failStep {
	case stepCancel:
		tc.cancel()

		return errors.Join(ctx.Err())
	case stepCopy:
		return errRepoStep
	default:
		return nil
	}
}

func (tc *repoCase) steps() repositoryCreate {
	return repositoryCreate{
		makeBundle: tc.makeBundle, send: tc.send,
		create: func(_ context.Context, launch func() error) (string, error) {
			err := launch()
			if err != nil {
				return "", err
			}

			return testWLID, nil
		},
		launch: func(context.Context) (port.Guest, error) {
			tc.order = append(tc.order, stepLaunch)
			if tc.failStep == stepLaunch {
				return nil, errRepoStep
			}

			return &tc.guest, nil
		},
	}
}

func TestCreateRepository(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	rapid.Check(t, func(run *rapid.T) { checkCreateRepository(run, dir) })

	for sz, want := range map[int64]string{0: "0 B", 5120: "5.1 KB", 50_900_000: "50.9 MB", 1_200_000_000: "1.2 GB"} {
		if got := bundleSize(sz); got != want {
			t.Fatalf("bundleSize(%d) = %q, want %q", sz, got, want)
		}
	}
}

func checkCreateRepository(run *rapid.T, dir string) {
	fix := new(repoCase)
	fix.dir = dir
	all := []string{"none", stepBundle, stepStderr, stepLaunch, stepCopy, stepCancel}
	fix.failStep = rapid.SampledFrom(all).Draw(run, "fail")
	fix.subCount = rapid.SampledFrom([]int{0, 1, 12}).Draw(run, "subs")
	fix.killMode = rapid.SampledFrom([]string{"ok", killFilesLeft, killOther}).Draw(run, "kill")
	fix.guest.err = killErrFor(fix.killMode)

	ctx, cancel := context.WithCancel(run.Context())
	defer cancel()

	fix.cancel = cancel

	var out io.Writer = &fix.stderr
	if fix.failStep == stepStderr {
		out = failingWriter{}
	}

	gotID, err := createRepository(ctx, "/repo", out, fix.steps())
	if fix.bundle != nil {
		_, statErr := fix.bundle.File.Stat()
		if !errors.Is(statErr, os.ErrClosed) {
			run.Fatalf("bundle file still open: %v", statErr)
		}
	}

	checkCreateOutcome(run, fix, gotID, err)
}

func checkCreateOutcome(run *rapid.T, fix *repoCase, gotID string, err error) {
	run.Helper()

	if fix.failStep == "none" {
		if err != nil || gotID != testWLID || fix.guest.killed.Load() ||
			!slices.Equal(fix.order, []string{stepBundle, stepLaunch, "send"}) {
			run.Fatalf("success: id=%q err=%v order=%v", gotID, err, fix.order)
		}

		checkRepositoryMessage(run, fix.stderr.String(), fix.subCount)

		return
	}

	checkCreateFailure(run, fix, gotID, err)
}

func checkCreateFailure(run *rapid.T, fix *repoCase, gotID string, err error) {
	run.Helper()

	wantKill := fix.failStep == stepCopy || fix.failStep == stepCancel
	if err == nil || gotID != "" || fix.guest.killed.Load() != wantKill {
		run.Fatalf("%s: id=%q err=%v killed=%t", fix.failStep, gotID, err, fix.guest.killed.Load())
	}

	earlyStop := fix.failStep == stepBundle || fix.failStep == stepStderr
	if earlyStop && (len(fix.order) != 1 || fix.stderr.Len() != 0) {
		run.Fatalf("%s wrote %q or ran %v", fix.failStep, fix.stderr.String(), fix.order)
	}

	if wantKill {
		checkKillError(run, fix, err)
	}
}

func checkKillError(run *rapid.T, fix *repoCase, err error) {
	run.Helper()

	if !fix.guest.alive {
		run.Fatalf("%s: kill got canceled context", fix.failStep)
	}

	wantErr, hint := killErrFor(fix.killMode), "'afakt workload delete --local "+testWLID+"'"
	if wantErr != nil && (!strings.Contains(err.Error(), hint) || !errors.Is(err, wantErr)) {
		run.Fatalf("%s/%s: unexpected error %v", fix.failStep, fix.killMode, err)
	}
}

func checkRepositoryMessage(run *rapid.T, msg string, subCount int) {
	run.Helper()

	want := "Copying commit abc123 (50.9 MB), without its history.\n" +
		"Only what's committed goes along. Everything else in the repository stays on this computer.\n"
	if !strings.HasPrefix(msg, want) || strings.Contains(msg, "\x1b") {
		run.Fatalf("unexpected message: %q", msg)
	}

	rest := strings.TrimPrefix(msg, want)
	expected, ok := map[int]string{0: "", 1: "Left out: 1 submodule (\"sub\\x1b[31ma\").\n"}[subCount]

	if ok && rest != expected {
		run.Fatalf("subCount %d: %q", subCount, rest)
	} else if !ok && (!strings.HasPrefix(rest, "Left out: 12 submodules (") ||
		!strings.HasSuffix(rest, ", and 2 more).\n") || strings.Count(rest, "sub\\x1b[31m") != 10) {
		run.Fatalf("many submodules line: %q", rest)
	}
}
