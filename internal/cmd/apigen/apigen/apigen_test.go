// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/apigen/apigen"
)

func TestFormats(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "a.go")

	err := os.WriteFile(file, []byte("package a\ntype  A  struct{}\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if status := apigen.Main([]string{"-format", file}, io.Discard); status != 0 {
		t.Fatalf("want status 0, got %d", status)
	}

	got, err := os.ReadFile(filepath.Clean(file))
	if err != nil || string(got) != "package a\n\ntype A struct{}\n" {
		t.Errorf("got %q and %v", got, err)
	}
}

func TestFails(t *testing.T) {
	t.Parallel()

	for status, args := range map[int][]string{
		1: {"-api", t.TempDir(), "-folder", "core/v1"},
		2: {"-unknown"},
	} {
		if got := apigen.Main(args, io.Discard); got != status {
			t.Errorf("%v: want status %d, got %d", args, status, got)
		}
	}
}

func TestBundles(t *testing.T) {
	t.Parallel()

	out := filepath.Join(t.TempDir(), "openapi.yaml")
	status := apigen.Main([]string{"-api", t.TempDir(), "-folder", "guest/v1", "-bundle", out}, io.Discard)

	if _, err := os.Stat(out); status != 1 || err == nil {
		t.Errorf("want status 1 and no file for a folder without files, got %d and %v", status, err)
	}
}
