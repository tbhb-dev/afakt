// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testkit

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

type exitError interface {
	error
	ExitCode() int
}

// CommandScripts returns script parameters and the absolute path to the linked command.
func CommandScripts(t *testing.T, name, path string, scripts embed.FS) (testscript.Params, string) {
	t.Helper()

	binary, err := filepath.Abs(binaryPath(t, path))
	if err != nil {
		t.Fatal(err)
	}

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
		name: func(script *testscript.TestScript, neg bool, args []string) {
			err := script.Exec(binary, args...)
			if neg {
				exit, ok := errors.AsType[exitError](err)
				if !ok || exit.ExitCode() != 1 {
					script.Fatalf("want exit 1, got %v", err)
				}
			} else if err != nil {
				script.Fatalf("%s: %v", name, err)
			}
		},
	}

	return params, binary
}

func binaryPath(t *testing.T, binary string) string {
	t.Helper()

	manifest := os.Getenv("RUNFILES_MANIFEST_FILE")
	if manifest == "" {
		return binary
	}

	data, err := os.ReadFile(manifest) // #nosec G304 G703 -- Bazel supplies this path.
	if err != nil {
		t.Fatal(err)
	}

	key := os.Getenv("TEST_WORKSPACE") + "/" + filepath.ToSlash(binary) + " "
	for line := range strings.Lines(string(data)) {
		if target, ok := strings.CutPrefix(strings.TrimSpace(line), key); ok {
			return filepath.FromSlash(target)
		}
	}

	t.Fatalf("missing %s in %s", binary, manifest)

	return ""
}
