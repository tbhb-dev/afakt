// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

// The link is a symbolic one on Linux and macOS, and a junction on Windows.
func TestResolve(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target, link := filepath.Join(root, "target"), filepath.Join(root, "link")
	file := filepath.Join(target, "file")

	err := errors.Join(os.Mkdir(target, 0o700), os.WriteFile(file, nil, 0o600),
		programs.New().Point(link, target))
	if err != nil {
		t.Fatal(err)
	}

	want, err := files.Resolve(file)
	if err != nil || filepath.Base(filepath.Dir(want)) != "target" || !filepath.IsAbs(want) ||
		strings.HasPrefix(want, `\\?\`) {
		t.Fatalf("the file itself is %q: %v", want, err)
	}

	got, err := files.Resolve(filepath.Join(link, "file"))
	if err != nil || got != want {
		t.Errorf("through the link it's %q, want %q: %v", got, want, err)
	}

	_, err = files.Resolve(filepath.Join(link, "none"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing file: %v", err)
	}
}
