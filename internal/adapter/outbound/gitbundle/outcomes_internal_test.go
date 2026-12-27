// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/driver/process"
	"go.tbhb.dev/afakt/internal/driver/process/host"
)

const (
	readCommit = "rev-parse --verify -q HEAD"
	makePack   = "'bundle create '*"
	beforeHEAD = "before HEAD"
	afterHEAD  = "after HEAD"
	beforePack = "before pack"
	cancelCopy = "canceled"
	injected   = "copy test injected Git failure"
)

// wrapGit runs the system Git, with a script at one selected command boundary.
func wrapGit(t *testing.T) func(pattern, before, after string) {
	t.Helper()

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	t.Setenv("COPY_TEST_GIT", gitPath)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	return func(pattern, before, after string) {
		t.Helper()
		write(t, filepath.Join(dir, "git"), `#!/bin/sh
set -eu
matches() {
  if [ "$1" = --git-dir ]; then shift 2; fi
  case "$*" in
    `+pattern+`) return 0 ;;
    *) return 1 ;;
  esac
}
if matches "$@"; then
  `+before+`
  "$COPY_TEST_GIT" "$@"
  `+after+`
else
  exec "$COPY_TEST_GIT" "$@"
fi
`)
	}
}

// copyRepository gives a test a fresh copy of a prepared repository, without a
// start of Git.
func copyRepository(t *testing.T, prepared string) string {
	t.Helper()

	root := t.TempDir()

	err := os.CopyFS(root, os.DirFS(prepared))
	if err != nil {
		t.Fatal(err)
	}

	return root
}

func TestBundleDuringRepositoryChange(t *testing.T) { //nolint:paralleltest // Uses PATH and HOME.
	prepared := repository(t, "sha1")
	commitFile(t, prepared, "file", "first contents")
	commitFile(t, prepared, "file", "second contents")
	// The checkout changes both the contents and the paths.
	commitFile(t, prepared, "extra", "second file")
	original := do(t, prepared, "rev-parse", "HEAD")

	for name, action := range map[string]string{ //nolint:paralleltest // The subtests set PATH.
		"checkout": `"$COPY_TEST_GIT" -C "$COPY_TEST_REPO" checkout -q HEAD~2`,
		"commit": `printf 'new contents' >"$COPY_TEST_REPO/file"
  "$COPY_TEST_GIT" -C "$COPY_TEST_REPO" -c user.name=Tester -c user.email=test@example.invalid commit -qam change`,
		"repack": `"$COPY_TEST_GIT" -C "$COPY_TEST_REPO" repack -ad`,
	} {
		for _, moment := range []string{beforeHEAD, afterHEAD, beforePack} {
			t.Run(name+" "+moment, func(t *testing.T) {
				checkRepositoryChange(t, copyRepository(t, prepared), original, action, moment)
			})
		}
	}
}

// checkRepositoryChange copies root while action changes it at moment. original
// is the commit that was checked out before.
func checkRepositoryChange(t *testing.T, root, original, action, moment string) {
	t.Helper()

	t.Setenv("COPY_TEST_REPO", root)
	hit := filepath.Join(t.TempDir(), "changed")
	t.Setenv("COPY_TEST_HIT", hit)

	wrap := wrapGit(t)
	action += "\n: >\"$COPY_TEST_HIT\""

	switch moment {
	case beforeHEAD:
		wrap("'"+readCommit+"'", action, "")
	case afterHEAD:
		wrap("'"+readCommit+"'", "", action)
	case beforePack:
		wrap(makePack, action, "")
	}

	bundle, err := makeBundle(t.Context(), root)
	if err != nil || bundle == nil {
		t.Fatal(err)

		return
	}
	defer func() { _ = bundle.file.Close() }()

	_, err = os.Stat(hit)
	if err != nil {
		t.Fatalf("repository change did not run: %v", err)
	}

	if moment == beforeHEAD {
		original = do(t, root, "rev-parse", "HEAD")
	}

	checkBundleObjects(t, root, original, bundle)
}

func checkBundleObjects(t *testing.T, root, source string, bundle *packed) {
	t.Helper()

	dest, header := unpack(t, bundle, bundle.Format)
	tree := do(t, root, "rev-parse", source+"^{tree}")

	if bundle.Source != source || do(t, dest, "rev-parse", bundle.Commit+"^{tree}") != tree ||
		do(t, dest, "show", "-s", "--format=%s", bundle.Commit) != "Copy of commit "+source ||
		do(t, dest, "rev-list", "--parents", "-n1", bundle.Commit) != bundle.Commit ||
		!strings.HasSuffix(header, bundle.Commit+" "+ref) || strings.Count(header, " refs/") != 1 {
		t.Fatalf("want source %s and tree %s, got source %s and header %q",
			source, tree, bundle.Source, header)
	}

	want := strings.Fields(do(t, dest, "rev-list", "--objects", "--no-object-names", bundle.Commit))
	got := strings.Fields(
		do(t, dest, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)"),
	)

	slices.Sort(want)
	slices.Sort(got)

	if !slices.Equal(got, want) {
		t.Fatalf("bundle objects = %v, want %v", got, want)
	}
}

func TestBundleCleanup(t *testing.T) { //nolint:paralleltest // Uses PATH and TMPDIR.
	testBundleOutcomes(t, func(t *testing.T, root, temp, step string) {
		t.Helper()
		runBundleOutcome(t, root, step)

		entries, err := os.ReadDir(temp)
		if err != nil || len(entries) != 0 {
			t.Fatalf("bundle left temporary entries %v: %v", entries, err)
		}
	})
}

func TestRepositoryUnchanged(t *testing.T) { //nolint:paralleltest // Uses PATH and TMPDIR.
	testBundleOutcomes(t, func(t *testing.T, root, _, step string) {
		t.Helper()

		before := repositoryFiles(t, root)
		runBundleOutcome(t, root, step)
		checkRepositoryFiles(t, root, before)
	})
}

func testBundleOutcomes(t *testing.T, check func(t *testing.T, root, temp, step string)) {
	t.Helper()

	prepared := repository(t, "sha1")
	commitFile(t, prepared, "file", "committed")
	write(t, filepath.Join(prepared, "file"), "staged")
	do(t, prepared, "add", "file")
	write(t, filepath.Join(prepared, "file"), "unstaged")

	err := os.Symlink("file", filepath.Join(prepared, "untracked"))
	if err != nil {
		t.Fatal(err)
	}

	for name, step := range map[string]string{
		"success": "", cancelCopy: cancelCopy,
		"version": "version", "read HEAD": "'" + readCommit + "'",
		"locate objects": "'rev-parse --path-format=absolute '*",
		"init":           "'init -q --bare '*",
		"read tree":      "'log '*",
		"write commit":   "'commit-tree '*",
		"write ref":      "'update-ref '*",
		"pack":           makePack, "read submodules": "'ls-tree '*",
	} {
		t.Run(name, func(t *testing.T) {
			root, temp := copyRepository(t, prepared), t.TempDir()
			t.Setenv("TMPDIR", temp)
			check(t, root, temp, step)
		})
	}
}

func runBundleOutcome(t *testing.T, root, step string) {
	t.Helper()

	ctx := t.Context()

	switch step {
	case "":
	case cancelCopy:
		ctx = cancelAtPack(t)
	default:
		wrapGit(t)(step, "echo '"+injected+"' >&2; exit 70", "")
	}

	bundle, err := makeBundle(ctx, root)
	if bundle != nil {
		t.Cleanup(func() {
			err := bundle.file.Close()
			if err != nil {
				t.Error(err)
			}
		})
	}

	if (bundle != nil) != (step == "") || !expectedBundleError(step, err) {
		t.Fatalf("copy at step %q: bundle %v, error %v", step, bundle, err)
	}
}

func expectedBundleError(step string, err error) bool {
	switch step {
	case "":
		return err == nil
	case cancelCopy:
		return errors.Is(err, context.Canceled)
	default:
		return err != nil && strings.Contains(err.Error(), injected)
	}
}

type readyChild struct {
	pid      int
	identity string
	err      error
}

// waitGone fails the test unless the child is soon gone. A killed process closes its
// files, which ends the copy, a moment before the system reports it as gone.
func (c readyChild) waitGone(t *testing.T) {
	t.Helper()

	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		after, err := host.Identity(context.Background(), c.pid)
		if errors.Is(err, process.ErrGone) || err == nil && after != c.identity {
			return
		}

		if time.Now().After(end) {
			t.Errorf("child %d still running (before %q, after %q): %v",
				c.pid, c.identity, after, err)

			return
		}
	}
}

// readReadyChild reads the child PID written to ready and captures its identity.
func readReadyChild(ctx context.Context, ready string) readyChild {
	//nolint:gosec // Test FIFO.
	out, err := exec.CommandContext(ctx, "/bin/cat", ready).Output()
	if err != nil {
		return readyChild{pid: 0, identity: "", err: err}
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return readyChild{
			pid:      0,
			identity: "",
			err:      fmt.Errorf("parse child PID %q: %w", out, err),
		}
	}

	identity, err := host.Identity(ctx, pid)
	if err != nil {
		return readyChild{
			pid:      pid,
			identity: "",
			err:      fmt.Errorf("child %d identity: %w", pid, err),
		}
	}

	return readyChild{pid: pid, identity: identity, err: nil}
}

// Starting a child and writing its ID to the FIFO tells the reader to record
// its identity and cancel. The test needs real processes, so it runs in real
// time. If the test fails, the child ends by itself after 60 seconds.
func cancelAtPack(t *testing.T) context.Context {
	t.Helper()

	ready := filepath.Join(t.TempDir(), "ready")

	err := exec.CommandContext(t.Context(), "mkfifo", ready).Run() //nolint:gosec // Test FIFO.
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("COPY_TEST_READY", ready)
	wrapGit(t)(makePack, `/bin/sleep 60 & echo $! >"$COPY_TEST_READY"; wait`, "")

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	reader := make(chan readyChild, 1)

	go func() {
		defer cancel()

		reader <- readReadyChild(ctx, ready)
	}()

	t.Cleanup(func() {
		cancel()

		child := <-reader
		if child.err != nil {
			t.Errorf("pack did not reach cancellation barrier: %v", child.err)

			return
		}

		child.waitGone(t)
	})

	return ctx
}

type fileState struct {
	content string
	mode    fs.FileMode
	mtime   time.Time
}

// repositoryFiles records each path, including directories and .git. For a
// symlink it records the target string without following the link.
func repositoryFiles(t *testing.T, root string) map[string]fileState {
	t.Helper()

	states := make(map[string]fileState)

	err := fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("stat %q: %w", path, err)
		}

		filename := filepath.Join(root, path)

		var content string

		switch {
		case info.Mode().IsRegular():
			data, failure := os.ReadFile(filename) //nolint:gosec // Test fixture.
			content, err = string(data), failure
		case info.Mode()&os.ModeSymlink != 0:
			content, err = os.Readlink(filename)
		}

		if err != nil {
			return fmt.Errorf("read %q: %w", path, err)
		}

		states[path] = fileState{content: content, mode: info.Mode(), mtime: info.ModTime()}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return states
}

func checkRepositoryFiles(t *testing.T, root string, before map[string]fileState) {
	t.Helper()

	after := repositoryFiles(t, root)
	for path, want := range before {
		if got, ok := after[path]; !ok || got != want {
			t.Errorf("%q after copy = %+v (exists: %v), before = %+v", path, got, ok, want)
		}
	}

	for path := range after {
		if _, ok := before[path]; !ok {
			t.Errorf("copy created %q", path)
		}
	}
}
