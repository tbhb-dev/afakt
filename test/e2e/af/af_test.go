// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af_test exercises the linked af binary.
package af_test

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

//go:embed testdata/*.txt
var scripts embed.FS

func TestAF(t *testing.T) {
	t.Parallel()

	params, binary := testkit.CommandScripts(t, "af", os.Getenv("AF_TEST_BINARY"), scripts)

	// The scripts run in their own folders, so they need absolute paths.
	prek, prekErr := filepath.Abs(os.Getenv("PREK_TEST_BINARY"))
	config, configErr := filepath.Abs(os.Getenv("PRECOMMIT_CONFIG"))

	err := errors.Join(prekErr, configErr)
	if err != nil {
		t.Fatal(err)
	}

	params.Setup = func(env *testscript.Env) error {
		env.Setenv("AF_BIN", binary)
		env.Setenv("PREK_BIN", prek)
		env.Setenv("PRECOMMIT_CONFIG", config)

		return nil
	}

	params.Cmds["age"] = age
	locks := locksFiles(t)
	params.Condition = func(name string) (bool, error) {
		if name != "locks" {
			return false, fmt.Errorf("%w: %s", errCondition, name)
		}

		return locks, nil
	}

	testscript.Run(t, params)
}

var errCondition = errors.New("unknown condition")

// locksFiles reports whether a file without permissions is unreadable. It isn't
// for root, or on Windows.
func locksFiles(t *testing.T) bool {
	t.Helper()

	const name = "locked"

	folder := t.TempDir()

	err := os.WriteFile(filepath.Join(folder, name), nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	_, err = fs.ReadFile(os.DirFS(folder), name)

	return errors.Is(err, fs.ErrPermission)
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
