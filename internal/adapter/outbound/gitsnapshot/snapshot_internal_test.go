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

	file := filepath.Join(root, name)

	err := os.MkdirAll(filepath.Dir(file), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(file, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

//nolint:paralleltest // The fixture isolates Git configuration through the environment.
func TestSources(t *testing.T) {
	root := repository(t)

	const (
		ignoreFile = ".gitignore"
		goneFile   = "gone"
	)

	name := "résumé space\nfile.go"
	write(t, root, name, "package p; func Old() {}")
	write(t, root, goneFile, goneFile)
	write(t, root, ignoreFile, "ignored\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-qm", "base")

	staged := "package p; type Staged int; func (Staged) Method() {}; const C = 1; var A, B = 1, 2"
	write(t, root, name, staged)
	runGit(t, root, "add", "--", name)
	write(t, root, name, "package p; func Disk() {}")
	write(t, root, "untracked", "untracked")
	write(t, root, "ignored", "ignored")

	err := os.Remove(filepath.Join(root, goneFile))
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
	checkView(t, index, []string{ignoreFile, goneFile, name}, name, "Staged", goneFile)
	checkView(t, commit, []string{ignoreFile, goneFile, name}, name, "Old", goneFile)
	checkSnapshotEdges(t, disk, commit, goneFile)

	for _, declaration := range []string{"Method", "C", "A", "B"} {
		checkDeclares(t, index, name, declaration, true)
	}
}

func checkSnapshotEdges(t *testing.T, disk, commit *Snapshot, goneFile string) {
	t.Helper()

	ctx := t.Context()

	has, err := disk.Has(ctx, goneFile)
	if err != nil || has {
		t.Fatalf("deleted tracked file has = %v, %v; want false", has, err)
	}

	_, err = disk.ReadAll(ctx, []string{goneFile})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted tracked file read = %v; want ErrNotExist", err)
	}

	got, err := commit.ReadAll(ctx, nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty ReadAll = %v, %v", got, err)
	}

	for _, entry := range []string{"no-tab", "100644 blob\tfile", "120000 blob abc\tlink"} {
		if _, _, ok := parseObjectEntry(entry, kindCommit); ok {
			t.Fatalf("accepted invalid object entry %q", entry)
		}
	}
}

const (
	ignoredFile = "ignored"
	nestedFile  = "nested/page"
)

func TestOpenDir(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	root := t.TempDir()

	for _, name := range []string{".git/config", "nested/.git/config", nestedFile, ignoredFile, "gitfile/.git"} {
		write(t, root, name, "contents")
	}

	write(t, root, ".gitignore", ignoredFile+"\n")

	if runtime.GOOS != "windows" {
		err := os.Symlink("nested", filepath.Join(root, "alias"))
		if err != nil {
			t.Fatal(err)
		}
	}

	snapshot, err := OpenDir(t.Context(), root)
	if err != nil || snapshot == nil {
		t.Fatal(err)

		return
	}

	checkList(t, snapshot, "", []string{".gitignore", ignoredFile, nestedFile})

	data, err := snapshot.ReadAll(t.Context(), []string{nestedFile})
	if err != nil || string(data[nestedFile]) != "contents" {
		t.Fatalf("read: %q, %v", data, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = OpenDir(ctx, root)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled walk: %v", err)
	}

	_, err = OpenDir(t.Context(), filepath.Join(root, "absent"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing root: %v", err)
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

//nolint:paralleltest // The fixture isolates Git configuration through the environment.
func TestConcurrentHasAndStages(t *testing.T) {
	root := repository(t)

	const goneFile = "gone"

	write(t, root, "present", "ok")
	write(t, root, goneFile, goneFile)
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-qm", "base")

	err := os.Remove(filepath.Join(root, goneFile))
	if err != nil {
		t.Fatal(err)
	}

	checkIndexStages(t, root)

	disk, err := OpenWorktree(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}

	results := make(chan bool, 8)

	for range 8 {
		go func() {
			has, _ := disk.Has(t.Context(), "present")
			gone, _ := disk.Has(t.Context(), goneFile)

			results <- has && !gone
		}()
	}

	for range 8 {
		if !<-results {
			t.Fatal("concurrent Has returned unexpected result")
		}
	}
}

func checkIndexStages(t *testing.T, root string) {
	t.Helper()

	oid := runGit(t, root, "rev-parse", "HEAD:present")

	if _, _, ok := parseObjectEntry("100644 "+oid+" 1\tconflict", kindIndex); ok {
		t.Fatal("accepted non-zero index stage")
	}

	name, gotOID, ok := parseObjectEntry("100644 "+oid+" 0\tpresent", kindIndex)
	if !ok || name != "present" || gotOID != oid {
		t.Fatalf("parseObjectEntry = %q, %q, %v", name, gotOID, ok)
	}
}
