// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitsnapshot_test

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

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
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
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.hooksPath")
	t.Setenv("GIT_CONFIG_VALUE_0", t.TempDir())
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.invalid")
	git(t, root, "init", "-q")
	return root
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // Test repository commands.
	cmd.Dir = dir
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s: %v", args, data, err)
	}
	return strings.TrimSuffix(string(data), "\n")
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSources(t *testing.T) {
	root := repository(t)
	name := "résumé space\nfile.go"
	write(t, root, name, "package p; func Old() {}")
	write(t, root, "gone", "gone")
	write(t, root, ".gitignore", "ignored\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
	write(t, root, name, "package p; type Staged int; func (Staged) Method() {}; const C = 1; var A, B = 1, 2")
	git(t, root, "add", "--", name)
	write(t, root, name, "package p; func Disk() {}")
	write(t, root, "untracked", "untracked")
	write(t, root, "ignored", "ignored")
	if err := os.Remove(filepath.Join(root, "gone")); err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	disk, err := gitsnapshot.OpenWorktree(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := gitsnapshot.OpenIndex(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := gitsnapshot.OpenCommit(ctx, root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	checkView(t, disk, []string{".gitignore", name, "untracked"}, name, "Disk", "untracked")
	checkView(t, index, []string{".gitignore", "gone", name}, name, "Staged", "gone")
	checkView(t, commit, []string{".gitignore", "gone", name}, name, "Old", "gone")
	for _, declaration := range []string{"Method", "C", "A", "B"} {
		ok, err := index.Declares(ctx, name, declaration)
		if err != nil || !ok {
			t.Fatalf("staged declaration %q: %v, %v", declaration, ok, err)
		}
	}
}

func checkView(t *testing.T, s *gitsnapshot.Snapshot, want []string, file, decl, other string) {
	t.Helper()
	ctx := t.Context()
	names, err := s.List(ctx, "")
	if err != nil || !slices.Equal(names, want) {
		t.Fatalf("files = %q, %v; want %q", names, err, want)
	}
	names, err = s.List(ctx, "rés")
	if err != nil || !slices.Equal(names, []string{file}) {
		t.Fatalf("prefix files = %q, %v", names, err)
	}
	for _, name := range []string{file, other, "ignored"} {
		has, err := s.Has(ctx, name)
		if err != nil || has != slices.Contains(want, name) {
			t.Fatalf("has %q = %v, %v", name, has, err)
		}
	}
	files, err := s.ReadAll(ctx, []string{file, other})
	if err != nil || !strings.Contains(string(files[file]), decl) || string(files[other]) != other {
		t.Fatalf("read files = %q, %v", files, err)
	}
	ok, err := s.Declares(ctx, file, decl)
	if err != nil || !ok {
		t.Fatalf("declares %q = %v, %v", decl, ok, err)
	}
	ok, err = s.Declares(ctx, file, "Missing")
	if err != nil || ok {
		t.Fatalf("declares missing name = %v, %v", ok, err)
	}
	if _, err := s.ReadAll(ctx, []string{file, "absent\nfile"}); err == nil || !strings.Contains(err.Error(), "absent") {
		t.Fatal("missing file returned successfully")
	}
}

func TestRootMergeBaseAndErrors(t *testing.T) {
	root := repository(t)
	write(t, root, "file", "")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
	base := git(t, root, "rev-parse", "HEAD")
	write(t, root, "file", "second")
	git(t, root, "commit", "-qam", "second")
	linked := filepath.Join(t.TempDir(), "linked worktree")
	git(t, root, "worktree", "add", "--detach", linked, base)
	ctx := t.Context()
	absolute, err := filepath.EvalSymlinks(linked)
	if err != nil {
		t.Fatal(err)
	}
	got, err := gitsnapshot.Root(ctx, linked)
	if err != nil || got != absolute {
		t.Fatalf("root = %q, %v; want %q", got, err, absolute)
	}
	got, err = gitsnapshot.MergeBase(ctx, root, base)
	if err != nil || got != base {
		t.Fatalf("merge base = %q, %v", got, err)
	}
	for _, rev := range []string{"missing", "--help"} {
		if _, err := gitsnapshot.MergeBase(ctx, root, rev); err == nil || !strings.Contains(err.Error(), "missing from this clone") {
			t.Fatalf("merge-base error for %q = %v", rev, err)
		}
		if _, err := gitsnapshot.OpenCommit(ctx, root, rev); err == nil {
			t.Fatalf("opened invalid commit %q", rev)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := gitsnapshot.Root(cancelled, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled root: %v", err)
	}
}
