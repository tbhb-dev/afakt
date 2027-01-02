// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"fmt"

	"github.com/spf13/cobra"

	agentsaf "go.tbhb.dev/afakt/internal/modules/agents/af"
	forgeaf "go.tbhb.dev/afakt/internal/modules/forge/af"
	identityaf "go.tbhb.dev/afakt/internal/modules/identity/af"
	knowledgeaf "go.tbhb.dev/afakt/internal/modules/knowledge/af"
	workloadsaf "go.tbhb.dev/afakt/internal/modules/workloads/af"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverclient"
)

func registerModules(
	root *cobra.Command,
	process cli.Process,
	output *cli.OutputFlags,
	mode func() (cli.OutputMode, error),
	server *serverclient.Session,
) error {
	knowledge, err := knowledgeaf.New(knowledgeaf.Deps{Process: process, Mode: mode})
	if err != nil {
		return fmt.Errorf("build the module knowledge: %w", err)
	}

	knowledge.RegisterCLI(root)
	forgeaf.New(forgeaf.Deps{Process: process, Mode: mode}).RegisterCLI(root)

	workloads, err := workloadsaf.New(workloadsaf.Deps{
		Client: server.Client, Process: process, Output: output,
	})
	if err != nil {
		return fmt.Errorf("build the module workloads: %w", err)
	}

	workloads.RegisterCLI(root)

	agents, err := agentsaf.New(agentsaf.Deps{
		Client: server.Client, Process: process, Output: output,
		Invocation:       server.Invocation,
		SecretInvocation: func() string { return server.SiblingInvocation("afakt-next") },
	})
	if err != nil {
		return fmt.Errorf("build the module agents: %w", err)
	}

	identityaf.New(identityaf.Deps{Process: process, Output: output}).RegisterCLI(root)

	agents.RegisterCLI(root)

	return nil
}
