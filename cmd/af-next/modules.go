// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"github.com/spf13/cobra"

	forgeaf "go.tbhb.dev/afakt/internal/modules/forge/af"
	knowledgeaf "go.tbhb.dev/afakt/internal/modules/knowledge/af"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

func registerModules(
	root *cobra.Command,
	process cli.Process,
	mode func() (cli.OutputMode, error),
) error {
	knowledge, err := knowledgeaf.New(knowledgeaf.Deps{Process: process, Mode: mode})
	if err != nil {
		return err
	}

	knowledge.RegisterCLI(root)
	forgeaf.New(forgeaf.Deps{Process: process, Mode: mode}).RegisterCLI(root)

	return nil
}
