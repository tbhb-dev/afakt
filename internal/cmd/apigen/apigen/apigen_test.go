// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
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
	args := []string{"-api", "../../../../api", "-folder", "guest/v1", "-bundle", out}

	if status := apigen.Main(args, io.Discard); status != 0 {
		t.Fatalf("want status 0, got %d", status)
	}

	data, err := os.ReadFile(filepath.Clean(out))
	if err != nil || !strings.Contains(string(data), `"operationId":"health"`) {
		t.Errorf("got %d bytes and %v", len(data), err)
	}

	args[1] = t.TempDir()
	if status := apigen.Main(args, io.Discard); status != 1 {
		t.Errorf("want status 1 for a folder without files, got %d", status)
	}
}

// A generated file gets the license, loses its unused imports, and loses the Handler that handler.go's type needs.
func TestTidies(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "gen.go")
	source := "package a\nimport (\n\"os\"\ny \"gopkg.in/yaml.v3\"\n)\n// Handler serves.\nfunc Handler() {}\n" +
		"func A() { os.Exit(0) }\n"

	err := os.WriteFile(file, []byte(source), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	status := apigen.Main([]string{"-generated", file}, io.Discard)
	got, err := os.ReadFile(filepath.Clean(file))
	want := "// SPDX-License-Identifier: Apache-2.0\n// Copyright Tony Burns\n\npackage a\n\nimport (\n\t\"os\"\n)\n\n" +
		"func A() { os.Exit(0) }\n"

	if status != 0 || err != nil || string(got) != want {
		t.Errorf("status %d, %v, got %q", status, err, got)
	}
}

const outFlag = "-out"

// The overlay is written, and the joined file is copied only when it passes.
func TestGroup(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	for name, text := range map[string]string{
		"lint.json": `{}`, "g/v1/index.yaml": "paths: {}", "good.yaml": "paths: {}",
		"bad.yaml": "components: {schemas: {A: {properties: {b_c: {}}}}}",
	} {
		err := os.MkdirAll(filepath.Join(folder, filepath.Dir(name)), 0o700)
		if err == nil {
			err = os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600)
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	out := filepath.Join(folder, "out.yaml")
	group := []string{"-api", folder, "-group", "g/v1"}

	for _, test := range []struct {
		args   []string
		status int
	}{
		{[]string{outFlag, out}, 0},
		{[]string{"-joined", filepath.Join(folder, "good.yaml"), outFlag, out}, 0},
		{[]string{"-joined", filepath.Join(folder, "bad.yaml"), outFlag, out + ".no"}, 1},
	} {
		if got := apigen.Main(append(group, test.args...), io.Discard); got != test.status {
			t.Errorf("%v: status %d", test.args, got)
		}
	}

	_, err := os.Stat(out + ".no")
	if err == nil {
		t.Error("a joined file that fails was copied")
	}
}
