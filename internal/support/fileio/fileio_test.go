// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package fileio_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/support/fileio"
)

func TestCreateReportsAFailure(t *testing.T) {
	t.Parallel()

	parent := filepath.Join(t.TempDir(), "file")

	err := os.WriteFile(parent, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = fileio.Create(filepath.Join(parent, "owner"))
	if err == nil {
		t.Error("made a lock inside a file")
	}
}

func TestLimit(t *testing.T) {
	t.Parallel()

	var kept strings.Builder

	writer := fileio.Limit(&kept, 5)

	for _, text := range []string{"abc", "def", "ghi"} {
		n, err := io.WriteString(writer, text)
		if n != len(text) || err != nil {
			t.Errorf("wrote %d of %q: %v", n, text, err)
		}
	}

	if kept.String() != "abcde" {
		t.Errorf("kept %q", kept.String())
	}
}

func TestReplace(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	path := filepath.Join(folder, "file")

	for _, want := range []string{"old", "new"} {
		before, _ := os.Stat(path)      // At first, there's none.
		_ = os.SameFile(before, before) // On Windows, only this reads the file's ID.

		err := fileio.Replace(path, []byte(want))
		after, _ := os.Stat(path)
		got, readErr := os.ReadFile(path) //nolint:gosec // The test's own folder.

		// Whoever reads the old file must not see a part of the new data in it.
		written := os.SameFile(before, after)
		if errors.Join(err, readErr) != nil || string(got) != want || written {
			t.Fatalf("Replace: %q, into the old file: %t, %v, %v", got, written, err, readErr)
		}
	}

	taken := filepath.Join(folder, "taken")

	err := os.Mkdir(taken, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	// A file can't take the place of a folder, and there's no such folder as "no".
	for _, path := range []string{taken, filepath.Join(folder, "no", "file")} {
		if fileio.Replace(path, nil) == nil {
			t.Errorf("Replace wrote %s", path)
		}
	}

	left, err := filepath.Glob(filepath.Join(folder, ".new-*"))
	if err != nil || len(left) > 0 {
		t.Errorf("Replace left %v: %v", left, err)
	}
}
