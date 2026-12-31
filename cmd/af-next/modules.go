// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"github.com/spf13/cobra"

	knowledgeaf "go.tbhb.dev/afakt/internal/modules/knowledge/af"
	workflowsaf "go.tbhb.dev/afakt/internal/modules/workflows/af"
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
	workflowsaf.RegisterCLI(root)

	return nil
}
