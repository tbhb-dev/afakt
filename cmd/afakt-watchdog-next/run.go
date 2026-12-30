// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/watchdog/afaktwatchdog"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

func run(ctx context.Context, proc cli.Process) int {
	module, err := afaktwatchdog.New(afaktwatchdog.Deps{
		Service: nil,
		Stdout:  proc.Stdout,
		Stderr:  proc.Stderr,
		Version: proc.Version,
		Args:    proc.Args,
	})
	if err != nil {
		var plain cli.OutputMode

		return cli.Exit(err, proc.Stderr, plain)
	}

	return module.Exit(module.Run(ctx))
}
