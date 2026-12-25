// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vulnscan_test exercises the linked vulnscan binary.
package vulnscan_test

import (
	"embed"
	"os"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

//go:embed testdata/*.txt
var scripts embed.FS

func TestVulnscan(t *testing.T) {
	t.Parallel()

	params, _ := testkit.CommandScripts(t, "vulnscan", os.Getenv("VULNSCAN_TEST_BINARY"), scripts)
	testscript.Run(t, params)
}
