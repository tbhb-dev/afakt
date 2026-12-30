// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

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

// The overlay is written, and the joined file is copied only when it passes.
func TestGroup(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	bad := "components: {schemas: {A: {properties: {b_c: {}}}}}"

	err := os.CopyFS(folder, fstest.MapFS{
		"lint.json":       {Data: []byte(`{}`), Mode: 0, ModTime: time.Time{}, Sys: nil},
		"g/v1/index.yaml": {Data: []byte("paths: {}"), Mode: 0, ModTime: time.Time{}, Sys: nil},
		"bad.yaml":        {Data: []byte(bad), Mode: 0, ModTime: time.Time{}, Sys: nil},
	})
	if err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(folder, "out.yaml")
	group := []string{"-api", folder, "-group", "g/v1", "-out"}

	for _, test := range []struct {
		args   []string
		status int
	}{
		{[]string{out}, 0},
		{[]string{out, "-joined", filepath.Join(folder, "g", "v1", "index.yaml")}, 0},
		{[]string{out + ".no", "-joined", filepath.Join(folder, "bad.yaml")}, 1},
	} {
		if got := apigen.Main(append(group, test.args...), io.Discard); got != test.status {
			t.Errorf("%v: status %d", test.args, got)
		}
	}

	_, err = os.Stat(out + ".no")
	if err == nil {
		t.Error("a joined file that fails was copied")
	}
}
