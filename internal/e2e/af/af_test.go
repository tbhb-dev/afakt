// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af_test exercises the linked af binary.
package af_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

type exitError interface {
	error
	ExitCode() int
}

func TestAF(t *testing.T) {
	t.Parallel()

	binary, err := filepath.Abs(os.Getenv("AF_TEST_BINARY"))
	if err != nil {
		t.Fatal(err)
	}

	var params testscript.Params

	params.Dir = "internal/e2e/af/testdata"
	params.Cmds = map[string]func(*testscript.TestScript, bool, []string){
		"af": func(script *testscript.TestScript, neg bool, args []string) {
			err := script.Exec(binary, args...)
			if neg {
				exit, ok := errors.AsType[exitError](err)
				if !ok || exit.ExitCode() != 1 {
					script.Fatalf("want exit 1, got %v", err)
				}
			} else if err != nil {
				script.Fatalf("af: %v", err)
			}
		},
	}
	testscript.Run(t, params)
}
