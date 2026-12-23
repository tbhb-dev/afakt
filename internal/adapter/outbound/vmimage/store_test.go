// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	domain "go.tbhb.dev/afakt/internal/domain/vmimage"
)

// A file that can't be read is reported, and the rest is listed. A workload
// whose image can't be known has an empty use.
func TestStoreBadFiles(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	digest := "sha256:" + strings.Repeat("a", 64)
	archive := "arm64-" + strings.Repeat("a", 64) + ".tar"

	writeFiles(t, root, map[string]string{
		archive: "image",
		"arm64-" + strings.Repeat("b", 64) + ".tar": "", // Empty.
		archive + ".Xy12ab":                         "a download",
		"local/1-good/vm-image":                     digest + "\n",
		"local/2-folder/vm-image/file":              "",
		"local/3-invalid/vm-image":                  "nonsense",
		"local/4-missing/spec":                      "{}",
		"run":                                       "not a folder",
	})

	found := read(t, root)
	if len(found.Images) != 1 || found.Images[0].Digest != digest {
		t.Fatalf("images: %+v", found.Images)
	}

	if !slices.Equal(found.Uses, []string{digest, "", "", "", ""}) {
		t.Fatalf("uses: %q", found.Uses)
	}

	// The empty image, three workloads and the server's folder.
	text := errors.Join(found.Skipped...).Error()
	for _, name := range []string{strings.Repeat("b", 64), "2-folder", "3-invalid", "4-missing", "run"} {
		if len(found.Skipped) != 5 || !strings.Contains(text, name) {
			t.Fatalf("skipped %s: %v", name, found.Skipped)
		}
	}
}

func TestStoreNoFolder(t *testing.T) {
	t.Parallel()

	found := read(t, filepath.Join(t.TempDir(), "none"))
	if len(found.Images)+len(found.Uses)+len(found.Skipped) != 0 {
		t.Fatalf("%+v", found)
	}
}

func read(t *testing.T, root string) domain.Inventory {
	t.Helper()

	var store vmimage.Store

	store.Folder = func() (string, error) { return root, nil }

	found, err := store.VMImages(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()

	for name, content := range files {
		path := filepath.Join(root, name)

		err := os.MkdirAll(filepath.Dir(path), 0o700)
		if err == nil {
			err = os.WriteFile(path, []byte(content), 0o600)
		}

		if err != nil {
			t.Fatal(err)
		}
	}
}
