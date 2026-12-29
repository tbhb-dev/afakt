// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package folders_test

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

// readable returns a folder, a directory in it that others can read, and a link to that.
func readable(t *testing.T) (string, string, string) {
	t.Helper()

	root := t.TempDir()
	open, link := filepath.Join(root, "open"), filepath.Join(root, "link")

	err := errors.Join(
		os.Mkdir(open, 0o700),
		os.Chmod(open, 0o755), // #nosec G302 -- Exercise the refusal and the repair.
		os.Symlink(open, link),
	)
	if err != nil {
		t.Fatal(err)
	}

	return root, open, link
}

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)

		return 0
	}

	return info.Mode().Perm()
}

func TestPrepareDirectory(t *testing.T) {
	t.Parallel()

	_, open, link := readable(t)

	err := folders.PrepareDirectory(link)
	if err == nil || mode(t, open) != 0o755 {
		t.Errorf("symbolic link: %v, mode %v", err, mode(t, open))
	}

	err = folders.PrepareDirectory(open)
	if err != nil || mode(t, open) != 0o700 {
		t.Errorf("repair: %v, mode %v", err, mode(t, open))
	}

	// Root owns this directory.
	if os.Geteuid() == 0 {
		return
	}

	err = folders.PrepareDirectory("/")
	if err == nil || !strings.Contains(err.Error(), `"/" must belong to the current user`) {
		t.Errorf("another user's directory: %v", err)
	}
}

// A change of permissions gets one warning, with the use and without the path. A new
// directory, one that's private already, and one that's refused get none.
func TestPrepareAndWarn(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	log := slog.New(slog.NewTextHandler(&logged, nil))
	root, open, link := readable(t)

	err := folders.PrepareAndWarn(t.Context(), log, link, "socket")
	if err == nil || logged.Len() != 0 {
		t.Errorf("symbolic link: %v, log %q", err, logged.String())
	}

	for _, path := range []string{open, open, filepath.Join(root, "new")} {
		err = folders.PrepareAndWarn(t.Context(), log, path, "socket")
		if err != nil {
			t.Fatal(err)
		}
	}

	const want = `level=WARN msg="changed a folder's permissions" folder=socket ` +
		"before=drwxr-xr-x after=drwx------\n"

	got := logged.String()
	if !strings.HasSuffix(got, want) || strings.Count(got, "\n") != 1 ||
		strings.Contains(got, root) {
		t.Errorf("log: %q", got)
	}
}

func TestSocketLimit(t *testing.T) {
	t.Parallel()

	// The limit counts bytes, and this letter has two.
	longest := strings.Repeat("s", socketLimit-2) + "é"
	fits, over := folders.CheckSocket(longest), folders.CheckSocket(longest+"s")

	if fits != nil || over == nil || !errors.Is(over, os.ErrInvalid) {
		t.Errorf("the longest path: %v, one byte more: %v", fits, over)

		return
	}

	for _, want := range []string{
		longest + "s",
		fmt.Sprintf("%d bytes", socketLimit+1),
		fmt.Sprintf("%d-byte limit", socketLimit),
	} {
		if !strings.Contains(over.Error(), want) {
			t.Errorf("error %q lacks %q", over, want)
		}
	}
}
