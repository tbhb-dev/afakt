// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af_test exercises the linked af binary.
package af_test

import (
	"embed"
	"errors"
	"os"
	"path/filepath"
	"testing"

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

	testscript.Run(t, params)
}
