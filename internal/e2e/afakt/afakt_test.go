// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt_test exercises the linked afakt binary.
package afakt_test

import (
	"cmp"
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

// Bazel stamps the test and the binary with the same build label.
var version = "dev"

type exitError interface {
	error
	ExitCode() int
}

//go:embed testdata/*.txt
var scripts embed.FS

func TestScripts(t *testing.T) {
	t.Parallel()

	binary, err := filepath.Abs(binaryPath(t))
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

	params.Setup = func(env *testscript.Env) error {
		label := cmp.Or(version, "dev") + "\n"

		return os.WriteFile(filepath.Join(env.WorkDir, "label"), []byte(label), 0o600)
	}

	params.Cmds = map[string]func(*testscript.TestScript, bool, []string){
		"afakt": func(script *testscript.TestScript, neg bool, args []string) {
			err := script.Exec(binary, args...)
			if neg {
				exit, ok := errors.AsType[exitError](err)
				if !ok || exit.ExitCode() != 1 {
					script.Fatalf("want exit 1, got %v", err)
				}
			} else if err != nil {
				script.Fatalf("afakt: %v", err)
			}
		},
	}
	testscript.Run(t, params)
}

func binaryPath(t *testing.T) string {
	t.Helper()

	binary := os.Getenv("AFAKT_TEST_BINARY")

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
