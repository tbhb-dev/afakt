// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitbundle"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/process"
)

const (
	failedAtEnd = "error after last byte"
	failedRead  = "read error"
	shellKilled = "killed"
	madeFolder  = "made" // Where a made bundle comes from. It reads no folder.
)

var _ error = (*exec.ExitError)(nil)

// copyProcess is a command of a copyGuest.
type copyProcess struct {
	app.Process

	command *exec.Cmd
	stdin   io.WriteCloser
}

func (p copyProcess) Stdin() io.WriteCloser { return p.stdin }

func (p copyProcess) Wait() (workload.Exit, error) {
	err := p.command.Wait()
	if _, ended := errors.AsType[*exec.ExitError](err); ended {
		err = nil
	}

	return workload.Exit{Code: p.command.ProcessState.ExitCode()}, errors.Join(err)
}

// Signal also reaches the shell's children. One that lives on would hold the output
// open, and Wait would never return.
func (p copyProcess) Signal(workload.Signal) error { return errors.Join(p.command.Cancel()) }

// copyGuest runs a copy on this computer, in a folder of its own, and stays after a
// failure.
type copyGuest struct {
	app.Guest

	folder string
	killed bool // Stops the shell after the checkout, before it can publish the ref.
	// shell, when set, stands in for the real shell. It starts no process.
	shell func(context.Context) app.Process
}

//nolint:ireturn // It wraps a guest, so it has to be one itself.
func (g copyGuest) Start(
	ctx context.Context, cmd workload.Command, out, stderr io.Writer,
) (app.Process, error) {
	const checkout = "\ngit read-tree --reset -u \"$3\"\n"

	if g.shell != nil {
		return g.shell(ctx), nil
	}

	args := slices.Clone(cmd.Args)

	place := slices.Index(args, "/workspace")
	if place < 0 {
		return nil, os.ErrInvalid
	}

	args[place] = g.folder
	if g.killed {
		args[2] = strings.Replace(args[2], checkout, checkout+"kill -KILL \"$$\"\n", 1)
	}

	//nolint:gosec // The copy's own command.
	command := exec.CommandContext(ctx, args[0], args[1:]...)
	command.Env = append(command.Environ(), cmd.Env...)
	command.Stdout, command.Stderr = out, stderr
	process.Group(command)

	stdin, err := command.StdinPipe()

	return copyProcess{
		Process: nil, command: command, stdin: stdin,
	}, errors.Join(err, command.Start())
}

func (copyGuest) Kill(context.Context) error { return nil }

// in returns the same guest with another folder.
func (g copyGuest) in(folder string) copyGuest {
	g.folder = folder

	return g
}

// madeBundle gives the copy another reader than the bundle's own file.
type madeBundle struct {
	info workload.BundleInfo
	data io.Reader
}

func (m madeBundle) Bundle(
	context.Context, string, string,
) (workload.BundleInfo, io.ReadCloser, error) {
	return m.info, io.NopCloser(m.data), nil
}

// copyComputer is a computer whose new workload runs guest.
type copyComputer struct {
	app.Host
	app.Boot
	app.Signals

	guest app.Guest
}

//nolint:ireturn // A stand-in has to return what Host.Open declares.
func (c copyComputer) Open(context.Context) (app.Boot, string, error) { return c, "", nil }

func (copyComputer) Prepare(context.Context) (app.Disk, error) {
	return app.Disk{Folder: "", Template: ""}, nil
}

func (copyComputer) Free(string) (uint64, error) { return workload.MinFreeSpace, nil }

func (copyComputer) Resolve(_ context.Context, image string) (string, error) { return image, nil }

//nolint:ireturn // A stand-in has to return what Boot.Launch declares.
func (c copyComputer) Launch(context.Context, app.Start) (app.Guest, error) { return c.guest, nil }

func (copyComputer) Hangup(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	return ctx, func() {}, false
}

// copyInto copies the repository in source to guest, as a create does.
func copyInto(
	ctx context.Context, repository app.Repository, source string, guest app.Guest,
) error {
	computer := copyComputer{Host: nil, Boot: nil, Signals: nil, guest: guest}
	service := app.Service{
		Host: computer, ModelSocket: nil, DiskSpace: computer, Signals: computer,
		Terminal: nil, Repository: repository, Unavailable: nil,
	}

	var opts workload.LocalOptions

	opts.Repository = source
	_, err := service.Create(ctx, opts, nil, io.Discard)

	return errors.Join(err)
}

// copyGit runs Git without its maintenance, which would change the repository while a
// test copies it.
func copyGit(t *testing.T, folder string, args ...string) string {
	t.Helper()

	out, err := tryGit(t, folder, args...)
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}

	return out
}

// tryGit is copyGit for a command that can fail.
func tryGit(t *testing.T, folder string, args ...string) (string, error) {
	t.Helper()

	//nolint:gosec // The test fixture supplies Git's arguments.
	cmd := exec.CommandContext(t.Context(), "git",
		append([]string{"-c", "maintenance.auto=false"}, args...)...)
	cmd.Dir = folder

	out, err := cmd.CombinedOutput()

	return strings.TrimSpace(string(out)), errors.Join(err)
}

// copyFixture makes a repository with one commit, and a guest that runs its
// commands on this computer. The caller sets HOME.
func copyFixture(t *testing.T) (copyGuest, string) {
	t.Helper()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	src := t.TempDir()
	copyGit(t, src, "init", "-q", "--template=")

	err := os.WriteFile(filepath.Join(src, "file"), []byte("committed\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	copyGit(t, src, "config", "user.name", "Bundle fixture")
	copyGit(t, src, "config", "user.email", "fixture@example.invalid")
	copyGit(t, src, "commit", "-qm", "earlier", "--allow-empty")
	copyGit(t, src, "add", "file")
	copyGit(t, src, "commit", "-qm", "fixture")

	return copyGuest{Guest: nil, folder: "", killed: false, shell: nil}, src
}

// readBundle returns the bundle of the repository in source, with its bytes.
func readBundle(t *testing.T, source string) (workload.BundleInfo, []byte) {
	t.Helper()

	info, bundle, err := gitbundle.Repository{}.Bundle(t.Context(), source, "")
	if err != nil || bundle == nil {
		t.Fatal(err)

		return info, []byte{}
	}

	data := make([]byte, info.Size)
	_, err = io.ReadFull(bundle, data)

	err = errors.Join(err, bundle.Close())
	if err != nil {
		t.Fatalf("read a bundle of %d bytes: %v", info.Size, err)
	}

	return info, data
}

// TestSendRepository runs the real shell and Git for one good copy and for a few
// interruptions at the places where they differ. Every run starts about ten
// processes, so the many cases of an interruption are in
// TestSendRepositoryEndsWhenInterrupted, which starts none.
func TestSendRepository(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	guest, source := copyFixture(t)
	info, data := readBundle(t, source)
	checkCopiedRepository(t, guest, source, info.Commit)

	for _, mode := range []string{"truncated", failedRead} {
		for _, cut := range []int{0, 1, len(data) / 2, len(data) - 1} {
			checkInterruptedCopy(t, guest.in(t.TempDir()), info, data, cut, mode)
		}
	}

	for _, mode := range []string{failedAtEnd, shellKilled} {
		checkInterruptedCopy(t, guest.in(t.TempDir()), info, data, len(data), mode)
	}
}

func checkCopiedRepository(t *testing.T, guest copyGuest, source, commit string) {
	t.Helper()

	dest := t.TempDir()

	err := copyInto(t.Context(), gitbundle.Repository{}, source,
		guest.in(dest))
	if err != nil {
		t.Fatal(err)
	}

	checkDetachedCopy(t, source, dest, commit)

	body, err := fs.ReadFile(os.DirFS(dest), "file")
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

	if copyGit(t, dest, "rev-parse", "HEAD~1") != commit {
		t.Fatal("a commit in the copy isn't on top of the source's commit")
	}
}

// checkDetachedCopy says that dest has the checked-out commit of source under its own
// ID, with the same history, a detached HEAD, and no ref or remote.
func checkDetachedCopy(t *testing.T, source, dest, commit string) {
	t.Helper()

	const log = "--format=%H %an <%ae> %s"

	for _, check := range []struct{ got, want string }{
		{commit, copyGit(t, source, "rev-parse", "HEAD")},
		{copyGit(t, dest, "rev-parse", "HEAD"), commit},
		{copyGit(t, dest, "rev-parse", "--symbolic-full-name", "HEAD"), "HEAD"},
		{copyGit(t, dest, "log", log), copyGit(t, source, "log", log)},
		{copyGit(t, dest, "status", "--porcelain"), ""},
		{copyGit(t, dest, "for-each-ref"), ""},
		{copyGit(t, dest, "remote"), ""},
	} {
		if check.got != check.want {
			t.Fatalf("the copied repository has %q, want %q", check.got, check.want)
		}
	}
}

func checkInterruptedCopy(
	t *testing.T, guest copyGuest, info workload.BundleInfo, data []byte, cut int, mode string,
) {
	t.Helper()

	var input io.Reader = bytes.NewReader(data[:cut])
	if mode == failedAtEnd || mode == shellKilled {
		input = bytes.NewReader(data)
	}

	if mode == failedRead || mode == failedAtEnd {
		input = io.MultiReader(input, iotest.ErrReader(io.ErrUnexpectedEOF))
	}

	guest.killed = mode == shellKilled

	// A hung copy fails the test, a slow one doesn't: a machine can be busy.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	err := copyInto(ctx, madeBundle{info: info, data: input}, madeFolder, guest)
	if err == nil || ctx.Err() != nil {
		t.Fatalf("%s at %d: copy must fail before the test deadline, got %v", mode, cut, err)
	}

	head, err := tryGit(t, guest.folder, "--git-dir=.git", "rev-parse", "--verify", "-q",
		"HEAD^{commit}")
	if err == nil {
		t.Fatalf("%s at %d: HEAD of an unfinished copy resolves to %s", mode, cut, head)
	}

	// The kill came after the checkout, so only the last line of the script was left.
	if mode == shellKilled {
		_, err = os.Stat(filepath.Join(guest.folder, "file"))
		if err != nil {
			t.Fatalf("the shell ended before the checkout: %v", err)
		}
	}
}

// slowFailure fails to read after a delay, as a read does on a busy machine.
type slowFailure struct{ delay time.Duration }

func (s slowFailure) Read([]byte) (int, error) {
	time.Sleep(s.delay)

	return 0, io.ErrUnexpectedEOF
}

// The read fails when the shell already waits for the bundle in a child. Ending the
// shell alone would leave that child with the output open, and the copy would wait
// for it forever, so the test gives it a time and reports a hang.
func TestSendRepositoryEndsWhenReadFailsLate(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	guest, source := copyFixture(t)
	info, _ := readBundle(t, source)
	late := madeBundle{info: info, data: slowFailure{delay: time.Second}}
	done := make(chan error, 1)

	go func() { done <- copyInto(t.Context(), late, madeFolder, guest.in(t.TempDir())) }()

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "read bundle") {
			t.Fatalf("a failed read: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the copy hangs after a failed read")
	}
}

func TestSendRepositoryError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	guest, source := copyFixture(t)
	info, data := readBundle(t, source)
	made := madeBundle{info: info, data: bytes.NewReader(data[:len(data)-1])}

	err := copyInto(t.Context(), made, madeFolder,
		guest.in(t.TempDir()))
	if err == nil || !strings.Contains(err.Error(), "early EOF") {
		t.Fatalf("cut bundle: %v", err)
	}

	t.Setenv("PATH", t.TempDir())

	made.data = bytes.NewReader(data)

	err = copyInto(t.Context(), made, madeFolder,
		guest.in(t.TempDir()))
	if err == nil || !strings.Contains(err.Error(), "--repo needs an image with sh and git") {
		t.Fatalf("missing Git: %v", err)
	}
}
