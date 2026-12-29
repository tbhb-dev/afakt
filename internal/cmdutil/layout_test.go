// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cmdutil_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// go-cli-013: a command's package has its folder's name without hyphens. What
// commands may print or call is in forbidigo's settings, in .golangci.yml.
func TestCommandPackages(t *testing.T) {
	t.Parallel()

	files := commandFiles(t)
	if len(files) == 0 {
		t.Fatal("missing internal/cmd sources")
	}

	for name, filename := range files {
		file, err := parser.ParseFile(token.NewFileSet(), filename, nil, parser.PackageClauseOnly)
		if err != nil || file == nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		want := strings.ReplaceAll(path.Base(path.Dir(name)), "-", "")
		got := file.Name.Name

		// External tests use Go's _test suffix.
		if strings.HasSuffix(name, "_test.go") {
			got = strings.TrimSuffix(got, "_test")
		}

		if got != want {
			t.Errorf("%s: package %s, want %s", name, got, want)
		}
	}
}

// commandFiles maps each Go file under internal/cmd to where the test reads it.
func commandFiles(t *testing.T) map[string]string {
	t.Helper()

	files := make(map[string]string)

	// Windows runfiles can have a manifest without a symlink tree.
	if manifest := os.Getenv("RUNFILES_MANIFEST_FILE"); manifest != "" {
		data, err := os.ReadFile(manifest) // #nosec G304 G703 -- Bazel supplies this path.
		if err != nil {
			t.Fatal(err)
		}

		prefix := os.Getenv("TEST_WORKSPACE") + "/internal/cmd/"

		for line := range strings.Lines(string(data)) {
			name, filename, _ := strings.Cut(strings.TrimSpace(line), " ")

			name, ok := strings.CutPrefix(name, prefix)
			if ok && strings.HasSuffix(name, ".go") {
				files["cmd/"+name] = filename
			}
		}

		return files
	}

	err := filepath.WalkDir("../cmd", func(filename string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(filename, ".go") {
			files[strings.TrimPrefix(filepath.ToSlash(filename), "../")] = filename
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}
