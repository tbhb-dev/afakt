// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktup_test exercises the linked afaktup binary.
package afaktup_test

import (
	"embed"
	"os"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/platform/testutil"
)

//go:embed testdata/*.txt
var scripts embed.FS

func TestScripts(t *testing.T) {
	t.Parallel()

	params, _ := testutil.CommandScripts(t, "afaktup", os.Getenv("AFAKTUP_TEST_BINARY"), scripts)
	testscript.Run(t, params)
}
