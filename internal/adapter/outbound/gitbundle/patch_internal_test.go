// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

const (
	sha1Format   = "sha1"
	sha256Format = "sha256"
)

func TestVerifyPatch(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	for _, format := range []string{sha1Format, sha256Format} { //nolint:paralleltest // The subtests set HOME.
		t.Run(format, func(t *testing.T) { checkExactPatch(t, format) })
	}
}

func checkExactPatch(t *testing.T, format string) {
	t.Helper()

	root := repository(t, format)
	write(t, filepath.Join(root, "delete"), "old\n")
	write(t, filepath.Join(root, "text"), "before\r\n")
	write(t, filepath.Join(root, "script"), "#!/bin/sh\n")
	do(t, root, "add", ".")
	do(t, root, "update-index", "--chmod=-x", "script")
	do(t, root, "commit", "-qm", "base")

	ids := strings.Fields(do(t, root, "rev-parse", "HEAD", "HEAD^{tree}"))
	base, unchanged := ids[0], ids[1]

	const changed = "changed payload"

	write(t, filepath.Join(root, "text"), changed+"\r\n")
	write(t, filepath.Join(root, "binary"), "\x00\x01\xff")
	write(t, filepath.Join(root, "café"), "new\n")

	err := errors.Join(os.Remove(filepath.Join(root, "delete")),
		os.Symlink("text", filepath.Join(root, "link")))
	if err != nil {
		t.Fatal(err)
	}

	do(t, root, "add", "-A")
	do(t, root, "update-index", "--chmod=+x", "script")
	do(t, root, "commit", "-qm", "change")
	tree := do(t, root, "rev-parse", "HEAD^{tree}")
	patch := makePatch(t, root, base, "HEAD")

	offset := bytes.Index(patch, []byte(changed))
	if offset < 0 {
		t.Fatal("fixture has no changed line")
	}

	changedPatch := bytes.Clone(patch)
	changedPatch[offset] = 'X'

	for _, trial := range []struct {
		name, tree string
		patch      []byte
		want       error
	}{
		{"exact", tree, patch, nil},
		{"empty", unchanged, nil, nil},
		{"changed byte", tree, changedPatch, ErrPatchMismatch},
	} {
		err := VerifyPatch(t.Context(), root, base, trial.tree, trial.patch)
		if !errors.Is(err, trial.want) {
			t.Fatalf("%s: got %v, want %v", trial.name, err, trial.want)
		}
	}

	checkPatchInputs(t, root, format, base, tree)
}

func makePatch(t *testing.T, root string, args ...string) []byte {
	t.Helper()

	path := filepath.Join(t.TempDir(), "change.patch")
	options := slices.Concat([]string{"diff", "--binary", "--full-index", "--output=" + path}, args)
	do(t, root, options...)

	patch := read(path)
	if patch == "" {
		t.Fatal("fixture did not produce a patch")
	}

	return []byte(patch)
}

func checkPatchInputs(t *testing.T, root, format, commit, tree string) {
	t.Helper()

	if format == sha256Format {
		err := VerifyPatch(t.Context(), root, commit[:40], tree, nil)
		if !errors.Is(err, errPatchObjectID) {
			t.Fatalf("short commit: want an object format error, got %v", err)
		}
	}

	err := VerifyPatch(t.Context(), root, strings.Repeat("f", len(commit)), tree, nil)
	if err == nil || errors.Is(err, ErrPatchMismatch) {
		t.Fatalf("missing commit: want a Git error, got %v", err)
	}

	t.Setenv("PATH", t.TempDir())

	err = VerifyPatch(t.Context(), root, commit, tree, make([]byte, maxPatchBytes+1))
	if !errors.Is(err, errPatchTooLarge) {
		t.Fatalf("oversize patch: want a limit error, got %v", err)
	}

	// Invalid IDs must be rejected before starting Git.
	rapid.Check(t, func(run *rapid.T) {
		bad := rapid.SampledFrom([]string{"HEAD", tree + "\n", strings.ToUpper(tree), tree[1:]}).
			Draw(run, "invalid object ID")

		base, expected := commit, tree
		if rapid.Bool().Draw(run, "invalid commit") {
			base = bad
		} else {
			expected = bad
		}

		err := VerifyPatch(run.Context(), root, base, expected, nil)
		if !errors.Is(err, errPatchObjectID) {
			run.Fatalf("invalid input reached Git: %v", err)
		}
	})
}

func TestVerifyPatchIsolated(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	keys := []string{
		"core.fsmonitor",
		"core.hooksPath",
		"filter.x.clean",
		"filter.x.smudge",
		"filter.x.process",
	}
	root, ran, set := hostile(t, keys)
	do(t, root, "commit", "-qm", "base")
	base := do(t, root, "rev-parse", "HEAD")
	write(t, filepath.Join(root, ".gitattributes"), "* filter=x\n")
	write(t, filepath.Join(root, "file"), "modified\n")
	write(t, filepath.Join(root, "new"), "new\n")
	do(t, root, "add", "-A")
	tree := do(t, root, "write-tree")
	patch := makePatch(t, root, "--cached")
	do(t, root, "reset", "--hard", base)
	set(keys)

	homeConfig := filepath.Join(os.Getenv("HOME"), ".gitconfig")
	do(t, root, "config", "--file", homeConfig, "safe.bareRepository", "explicit")
	do(t, root, "config", "--file", homeConfig, "core.hooksPath", filepath.Dir(ran))
	before := patchSourceSnapshot(t, root)

	err := VerifyPatch(t.Context(), root, base, tree, patch)
	if err != nil || !maps.Equal(before, patchSourceSnapshot(t, root)) || read(ran) != "" {
		t.Fatalf("verify: %v, program ran: %q, or source changed", err, read(ran))
	}
}

func patchSourceSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()

	source := os.DirFS(root)
	snapshot := make(map[string]string)

	err := fs.WalkDir(source, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk source: %w", err)
		}

		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("stat %q: %w", path, err)
		}

		snapshot[path] = info.Mode().String()
		if !entry.IsDir() {
			data, err := fs.ReadFile(source, path)
			if err != nil {
				return fmt.Errorf("read %q: %w", path, err)
			}

			snapshot[path] += string(data)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return snapshot
}

func TestVerifyPatchPaths(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	root := repository(t, sha1Format)

	err := os.Symlink("../outside", filepath.Join(root, "link"))
	if err != nil {
		t.Fatal(err)
	}

	do(t, root, "add", "link")
	do(t, root, "commit", "-qm", "link")
	ids := strings.Fields(do(t, root, "rev-parse", "HEAD", "HEAD^{tree}"))

	for _, path := range []string{"../x", ".git/config", "link/x"} {
		patch := fmt.Sprintf("diff --git a/%s b/%s\nnew file mode 100644\n--- /dev/null\n"+
			"+++ b/%s\n@@ -0,0 +1 @@\n+x\n", path, path, path)

		err := VerifyPatch(t.Context(), root, ids[0], ids[1], []byte(patch))
		if err == nil || !errors.Is(err, ErrPatchMismatch) ||
			!strings.Contains(err.Error(), "git apply") {
			t.Errorf("%s: want Git to refuse the path, got %v", path, err)
		}
	}
}

func TestVerifyPatchCanceled(t *testing.T) {
	root := repository(t, sha1Format)
	ids := strings.Fields(do(t, root, "rev-parse", "HEAD", "HEAD^{tree}"))

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}

	bin, temp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	entered := filepath.Join(bin, "entered")
	write(t, filepath.Join(bin, "git"), "#!/bin/sh\n"+
		"if [ \"$3\" = apply ]; then echo ready >'"+entered+"'; exec /bin/sleep 10; fi\n"+
		"exec '"+gitPath+"' \"$@\"\n")

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- VerifyPatch(ctx, root, ids[0], ids[1], []byte("patch")) }()

	waitForPatchApply(ctx, t, entered, done)
	cancel()

	select {
	case err := <-done:
		files, readErr := os.ReadDir(temp)
		if !errors.Is(err, context.Canceled) || readErr != nil || len(files) != 0 {
			t.Fatalf("verify: %v, scratch entries: %v, read error: %v", err, files, readErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("verification did not stop after cancellation")
	}
}

func waitForPatchApply(ctx context.Context, t *testing.T, entered string, done <-chan error) {
	t.Helper()

	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()

	for read(entered) == "" {
		select {
		case err := <-done:
			t.Fatalf("verification ended before apply: %v", err)
		case <-ctx.Done():
			t.Fatal("Git did not get to apply")
		case <-tick.C:
		}
	}
}
