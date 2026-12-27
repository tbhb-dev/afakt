// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload_test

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
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	failedAtEnd = "error after last byte"
	shellKilled = "killed"
)

// copyGuest unpacks the copy into a folder of this computer, and stays after a
// failure.
type copyGuest struct {
	port.Guest

	folder string
	killed bool // Stops the shell after the checkout, before it can publish the ref.
}

//nolint:ireturn // It wraps a guest, so it has to be one itself.
func (g copyGuest) Start(
	ctx context.Context, cmd workload.Command, out, stderr io.Writer,
) (port.Process, error) {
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

	cmd.Args = args
	proc, err := g.Guest.Start(ctx, cmd, out, stderr)

	return proc, errors.Join(err)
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
type copyTarget struct{ guest port.Guest }

//nolint:ireturn // The copy calls its target through an interface, also in tests.
func (t copyTarget) Launch(
	_ context.Context, before func() error,
) (string, port.Guest, error) {
	return "wl-test", t.guest, before()
}

// copyInto copies the repository in source to guest, as a create does.
func copyInto(
	ctx context.Context, repository app.Repository, source string, guest port.Guest,
) error {
	_, err := app.CreateWithRepository(
		ctx, source, io.Discard, repository, copyTarget{guest: guest},
	)

	return errors.Join(err)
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

// copyFixture makes a repository with one commit, and a guest that runs its
// commands on this computer. The caller sets HOME.
func copyFixture(t *testing.T) (copyGuest, string) {
	t.Helper()

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	var spec workload.WorkloadSpec

	guest, err := vmprovidertest.NewProcessVMProvider().Launch(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}

	src := t.TempDir()
	copyGit(t, src, "init", "-q", "--template=")

	err = os.WriteFile(filepath.Join(src, "file"), []byte("committed\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	copyGit(t, src, "add", "file")
	copyGit(t, src, "config", "user.name", "Bundle fixture")
	copyGit(t, src, "config", "user.email", "fixture@example.invalid")
	copyGit(t, src, "commit", "-qm", "fixture")

	return copyGuest{Guest: guest, folder: "", killed: false}, src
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

// A command that can't get to the guest ends a create with a repository before it
// makes a folder or reads the repository.
func TestCreateWithRepositoryRefusesCommand(t *testing.T) {
	assets := filepath.Join(t.TempDir(), "assets")
	t.Setenv("AFAKT_STORAGE_ASSETS", assets)

	var (
		opts   workload.LocalOptions
		stderr bytes.Buffer
	)

	opts.Repository = filepath.Join(assets, "missing")

	workloadID, err := (localworkload.Workloads{}).
		Create(t.Context(), opts, []string{"\xff"}, &stderr)
	_, statErr := os.Stat(assets)

	if workloadID != "" || !errors.Is(err, os.ErrInvalid) || stderr.Len() != 0 ||
		!errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("got %q, %v, %q, and the folder: %v", workloadID, err, &stderr, statErr)
	}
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

	ctx, cancel := context.WithTimeout(run.Context(), 3*time.Second)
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
