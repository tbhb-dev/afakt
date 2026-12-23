// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af_test exercises the linked af binary.
package af_test

import (
	"embed"
	"os"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

//go:embed testdata/*.txt
var scripts embed.FS

func TestAF(t *testing.T) {
	t.Parallel()

	params, _ := testkit.CommandScripts(t, "af", os.Getenv("AF_TEST_BINARY"), scripts)
	testscript.Run(t, params)
}
