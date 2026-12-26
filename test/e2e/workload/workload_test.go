// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"embed"
	"os"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

//go:embed testdata/*.txt
var scripts embed.FS

func TestLocalRun(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keep hypervisor socket paths short.

	params, cli := testkit.CommandScripts(t, "afakt", os.Getenv("AFAKT_TEST_CLI"), scripts)
	supervisor := testkit.Binary(t, os.Getenv("AFAKT_TEST_SUPERVISOR"))
	hypervisor := testkit.Binary(t, os.Getenv("AFAKT_TEST_HYPERVISOR"))
	params.Setup = func(env *testscript.Env) error {
		env.Setenv("CLI", cli)
		env.Setenv("SUPERVISOR", supervisor)
		env.Setenv("HYPERVISOR", hypervisor)

		return nil
	}

	testscript.Run(t, params)
}
