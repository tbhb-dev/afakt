// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktrelease"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

func registerModules(root *cobra.Command, process cli.Process) error {
	mod, err := afaktrelease.New(afaktrelease.Deps{Process: process})
	if err != nil {
		return err
	}

	mod.RegisterCLI(root)

	return nil
}
