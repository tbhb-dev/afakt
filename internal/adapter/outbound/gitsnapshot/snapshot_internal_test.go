// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitsnapshot

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func repository(t *testing.T) string {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("fixture requires file names with newlines")
	}

	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "GIT_") {
			t.Setenv(key, "")

			err := os.Unsetenv(key)
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_TEMPLATE_DIR", t.TempDir())
	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.name", "Test")
	runGit(t, root, "config", "user.email", "test@example.invalid")

	return root
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // Test repository commands use separate arguments.
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir

	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s: %v", args, data, err)
	}

	return strings.TrimSuffix(string(data), "\n")
}

func write(t *testing.T, root, name, content string) {
	t.Helper()

	err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

//nolint:paralleltest // The fixture isolates Git configuration through the environment.
func TestSources(t *testing.T) {
	root := repository(t)

	const ignoreFile = ".gitignore"

	name := "résumé space\nfile.go"
	write(t, root, name, "package p; func Old() {}")
	write(t, root, "gone", "gone")
	write(t, root, ignoreFile, "ignored\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-qm", "base")

	staged := "package p; type Staged int; func (Staged) Method() {}; const C = 1; var A, B = 1, 2"
	write(t, root, name, staged)
	runGit(t, root, "add", "--", name)
	write(t, root, name, "package p; func Disk() {}")
	write(t, root, "untracked", "untracked")
	write(t, root, "ignored", "ignored")

	err := os.Remove(filepath.Join(root, "gone"))
	if err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()

	disk, err := OpenWorktree(ctx, root)
	if err != nil || disk == nil {
		t.Errorf("open disk: %v", err)

		return
	}

	index, err := OpenIndex(ctx, root)
	if err != nil || index == nil {
		t.Errorf("open index: %v", err)

		return
	}

	commit, err := OpenCommit(ctx, root, "HEAD")
	if err != nil || commit == nil {
		t.Errorf("open commit: %v", err)

		return
	}

	checkView(t, disk, []string{ignoreFile, name, "untracked"}, name, "Disk", "untracked")
	checkView(t, index, []string{ignoreFile, "gone", name}, name, "Staged", "gone")
	checkView(t, commit, []string{ignoreFile, "gone", name}, name, "Old", "gone")

	for _, declaration := range []string{"Method", "C", "A", "B"} {
		checkDeclares(t, index, name, declaration, true)
	}
}

func checkView(t *testing.T, snapshot *Snapshot, want []string, file, decl, other string) {
	t.Helper()
	ctx := t.Context()

	checkList(t, snapshot, "", want)
	checkList(t, snapshot, "rés", []string{file})

	for _, name := range []string{file, other, "ignored"} {
		has, err := snapshot.Has(ctx, name)
		if err != nil || has != slices.Contains(want, name) {
			t.Fatalf("has %q = %v, %v", name, has, err)
		}
	}

	files, err := snapshot.ReadAll(ctx, []string{file, other})
	if err != nil || !strings.Contains(string(files[file]), decl) || string(files[other]) != other {
		t.Fatalf("read files = %q, %v", files, err)
	}

	checkDeclares(t, snapshot, file, decl, true)
	checkDeclares(t, snapshot, file, "Missing", false)

	_, err = snapshot.ReadAll(ctx, []string{file, "absent\nfile"})
	if err == nil || !strings.Contains(err.Error(), "absent") {
		t.Fatal("missing file returned successfully")
	}
}

func checkList(t *testing.T, s *Snapshot, prefix string, want []string) {
	t.Helper()

	names, err := s.List(t.Context(), prefix)
	if err != nil || !slices.Equal(names, want) {
		t.Fatalf("files with prefix %q = %q, %v; want %q", prefix, names, err, want)
	}
}

func checkDeclares(t *testing.T, s *Snapshot, file, name string, want bool) {
	t.Helper()

	found, err := s.Declares(t.Context(), file, name)
	if err != nil || found != want {
		t.Fatalf("declares %q = %v, %v; want %v", name, found, err, want)
	}
}

//nolint:paralleltest // The fixture isolates Git configuration through the environment.
func TestRootMergeBaseAndErrors(t *testing.T) {
	root := repository(t)
	write(t, root, "file", "")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-qm", "base")
	base := runGit(t, root, "rev-parse", "HEAD")
	write(t, root, "file", "second")
	runGit(t, root, "commit", "-qam", "second")
	linked := filepath.Join(t.TempDir(), "linked worktree")
	runGit(t, root, "worktree", "add", "--detach", linked, base)
	ctx := t.Context()

	absolute, err := filepath.EvalSymlinks(linked)
	if err != nil {
		t.Fatal(err)
	}

	got, err := Root(ctx, linked)
	if err != nil || got != absolute {
		t.Fatalf("root = %q, %v; want %q", got, err, absolute)
	}

	got, err = MergeBase(ctx, root, base)
	if err != nil || got != base {
		t.Fatalf("merge base = %q, %v", got, err)
	}

	for _, rev := range []string{strings.Repeat("f", 40), "--help"} {
		_, err := MergeBase(ctx, root, rev)
		if err == nil || !strings.Contains(err.Error(), "missing from this clone") {
			t.Fatalf("merge-base error for %q = %v", rev, err)
		}
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	_, err = Root(cancelled, root)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled root: %v", err)
	}
}

func FuzzDecodeBatch(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = decodeBatch(t.Context(), []string{"file"}, data)
	})
}
