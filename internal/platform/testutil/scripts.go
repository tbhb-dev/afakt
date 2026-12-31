// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testutil

import (
	"cmp"
	"embed"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

// CommandScripts returns script parameters and the absolute path to the linked command.
func CommandScripts(t *testing.T, name, path string, scripts embed.FS) (testscript.Params, string) {
	t.Helper()

	binary := Binary(t, path)

	fixtures, err := fs.Sub(scripts, "testdata")
	if err != nil {
		t.Fatal(err)
	}

	var params testscript.Params

	params.Dir = t.TempDir()

	err = os.CopyFS(params.Dir, fixtures)
	if err != nil {
		t.Fatal(err)
	}

	params.Cmds = map[string]func(*testscript.TestScript, bool, []string){
		name: Command(name, binary),
	}

	return params, binary
}

// Command returns the script command name, which runs the linked command binary.
// After "!", it must exit with the status in the script's variable EXIT, or with 1.
func Command(name, binary string) func(*testscript.TestScript, bool, []string) {
	return func(script *testscript.TestScript, neg bool, args []string) {
		want := "exit status " + cmp.Or(script.Getenv("EXIT"), "1")

		err := script.Exec(binary, args...)
		if neg && (err == nil || err.Error() != want) {
			script.Fatalf("want %s, got %v", want, err)
		} else if !neg && err != nil {
			script.Fatalf("%s: %v", name, err)
		}
	}
}

// Binary returns the absolute path of the linked command that Bazel names path.
func Binary(t *testing.T, path string) string {
	t.Helper()

	binary, err := filepath.Abs(Runfile(t, path))
	if err != nil {
		t.Fatal(err)
	}

	return binary
}

// Runfile returns the path of a file that Bazel supplies to the test. Windows can
// have a runfiles manifest without a symlink tree.
func Runfile(t *testing.T, name string) string {
	t.Helper()

	manifest := os.Getenv("RUNFILES_MANIFEST_FILE")
	if manifest == "" {
		return name
	}

	data, err := os.ReadFile(manifest) // #nosec G304 G703 -- Bazel supplies this path.
	if err != nil {
		t.Fatal(err)
	}

	// A file of another repository has a path that starts with "../".
	key := path.Join(os.Getenv("TEST_WORKSPACE"), filepath.ToSlash(name)) + " "
	for line := range strings.Lines(string(data)) {
		if target, ok := strings.CutPrefix(strings.TrimSpace(line), key); ok {
			return filepath.FromSlash(target)
		}
	}

	t.Fatalf("missing %s in %s", name, manifest)

	return ""
}
