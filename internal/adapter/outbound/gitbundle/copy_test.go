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

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitbundle"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/process"
)

const (
	failedAtEnd = "error after last byte"
	shellKilled = "killed"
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
}

//nolint:ireturn // It wraps a guest, so it has to be one itself.
func (g copyGuest) Start(
	ctx context.Context, cmd workload.Command, out, stderr io.Writer,
) (app.Process, error) {
	const checkout = "\ngit read-tree --reset -u \"$3\"\n"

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
	context.Context, string,
) (workload.BundleInfo, io.ReadCloser, error) {
	return m.info, io.NopCloser(m.data), nil
}

// copyTarget is a new workload whose guest already runs.
type copyTarget struct{ guest app.Guest }

//nolint:ireturn // The copy calls its target through an interface, also in tests.
func (t copyTarget) Launch(
	_ context.Context, before func() error,
) (string, app.Guest, error) {
	return "wl-test", t.guest, before()
}

// copyInto copies the repository in source to guest, as a create does.
func copyInto(
	ctx context.Context, repository app.Repository, source string, guest app.Guest,
) error {
	_, err := app.CreateWithRepository(
		ctx, source, io.Discard, repository, copyTarget{guest: guest},
	)

	return errors.Join(err)
}

// copyGit runs Git without its maintenance, which would change the repository while a
// test copies it.
func copyGit(t *testing.T, folder string, args ...string) string {
	t.Helper()

	//nolint:gosec // The test fixture supplies Git's arguments.
	cmd := exec.CommandContext(t.Context(), "git",
		append([]string{"-c", "maintenance.auto=false"}, args...)...)
	cmd.Dir = folder

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}

	return strings.TrimSpace(string(out))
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

	copyGit(t, src, "add", "file")
	copyGit(t, src, "config", "user.name", "Bundle fixture")
	copyGit(t, src, "config", "user.email", "fixture@example.invalid")
	copyGit(t, src, "commit", "-qm", "fixture")

	return copyGuest{Guest: nil, folder: "", killed: false}, src
}

// readBundle returns the bundle of the repository in source, with its bytes.
func readBundle(t *testing.T, source string) (workload.BundleInfo, []byte) {
	t.Helper()

	info, bundle, err := gitbundle.Repository{}.Bundle(t.Context(), source)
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

func TestSendRepository(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	guest, source := copyFixture(t)
	info, data := readBundle(t, source)
	checkCopiedRepository(t, guest, source, info.Commit)

	rapid.Check(t, func(run *rapid.T) {
		checkInterruptedCopy(
			run,
			guest.in(t.TempDir()),
			info,
			data,
		)
	})
}

func checkCopiedRepository(t *testing.T, guest copyGuest, source, commit string) {
	t.Helper()

	dest := t.TempDir()

	err := copyInto(t.Context(), gitbundle.Repository{}, source,
		guest.in(dest))
	if err != nil {
		t.Fatal(err)
	}

	if copyGit(t, dest, "symbolic-ref", "--short", "HEAD") != gitbundle.Branch ||
		copyGit(t, dest, "rev-parse", "HEAD") != commit ||
		copyGit(t, dest, "status", "--porcelain") != "" || copyGit(t, dest, "remote") != "" {
		t.Fatal("the copied repository differs from the bundle")
	}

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
	t.Log(copyGit(t, dest, "log", "-2", "--format=%s"))
}

func checkInterruptedCopy(
	run *rapid.T, guest copyGuest, info workload.BundleInfo, data []byte,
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

	guest.killed = mode == shellKilled

	ctx, cancel := context.WithTimeout(run.Context(), 30*time.Second)
	defer cancel()

	err := copyInto(ctx, madeBundle{info: info, data: input}, "", guest)
	if err == nil || ctx.Err() != nil {
		run.Fatalf("copy must fail before the test deadline, got %v", err)
	}

	ref := filepath.Join(guest.folder, ".git", "refs", "heads", gitbundle.Branch)

	_, err = os.Stat(ref)
	if !errors.Is(err, os.ErrNotExist) {
		run.Fatalf("copy ref must be absent, stat returned %v", err)
	}
}

func TestSendRepositoryError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	guest, source := copyFixture(t)
	info, data := readBundle(t, source)
	made := madeBundle{info: info, data: bytes.NewReader(data[:len(data)-1])}

	err := copyInto(t.Context(), made, "",
		guest.in(t.TempDir()))
	if err == nil || !strings.Contains(err.Error(), "early EOF") {
		t.Fatalf("cut bundle: %v", err)
	}

	t.Setenv("PATH", t.TempDir())

	made.data = bytes.NewReader(data)

	err = copyInto(t.Context(), made, "",
		guest.in(t.TempDir()))
	if err == nil || !strings.Contains(err.Error(), "--repo needs an image with sh and git") {
		t.Fatalf("missing Git: %v", err)
	}
}
