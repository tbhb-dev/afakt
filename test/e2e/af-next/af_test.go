// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af_test exercises the linked af binary.
package af_test

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/platform/testutil"
)

//go:embed testdata/*.txt
var scripts embed.FS

func TestAF(t *testing.T) {
	t.Parallel()

	params, _ := testutil.CommandScripts(t, "af", os.Getenv("AF_NEXT_TEST_BINARY"), scripts)

	params.Cmds["age"] = age
	params.Cmds["capture"] = capture

	testscript.Run(t, params)
}

// age makes everything in a folder an hour old. Unpacked files are new.
func age(script *testscript.TestScript, _ bool, args []string) {
	past := time.Now().Add(-time.Hour)

	script.Check(filepath.WalkDir(script.MkAbs(args[0]),
		func(name string, _ fs.DirEntry, err error) error {
			// #nosec G122 -- The test owns this folder.
			return errors.Join(err, os.Chtimes(name, past, past))
		}))
}

// capture sets a variable to the standard output of the last program.
func capture(script *testscript.TestScript, negated bool, args []string) {
	if negated || len(args) != 1 {
		script.Fatalf("usage: capture NAME")
	}

	script.Setenv(args[0], strings.TrimSpace(script.ReadFile("stdout")))
}
