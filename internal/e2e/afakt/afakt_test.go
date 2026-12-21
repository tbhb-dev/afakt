// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt_test exercises the linked afakt binary.
package afakt_test

import (
	"cmp"
	"embed"
	"os"
	"path/filepath"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// Bazel stamps the test and the binary with the same build label.
var version = "dev"

//go:embed testdata/*.txt
var scripts embed.FS

func TestScripts(t *testing.T) {
	t.Parallel()

	params := testkit.CommandScripts(t, "afakt", os.Getenv("AFAKT_TEST_BINARY"), scripts)
	params.Setup = func(env *testscript.Env) error {
		label := cmp.Or(version, "dev") + "\n"

		return os.WriteFile(filepath.Join(env.WorkDir, "label"), []byte(label), 0o600)
	}

	testscript.Run(t, params)
}
