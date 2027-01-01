// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"fmt"

	"github.com/spf13/cobra"

	agentsafakt "go.tbhb.dev/afakt/internal/modules/agents/afakt"
	modelsafakt "go.tbhb.dev/afakt/internal/modules/models/afakt"
	secretsafakt "go.tbhb.dev/afakt/internal/modules/secrets/afakt"
	workloadsafakt "go.tbhb.dev/afakt/internal/modules/workloads/afakt"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/terminal"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// shared is what the commands of the modules use.
type shared struct {
	client             func() (*sdk.Client, error)
	invocation         func() string // The start of a command line to the same server.
	workloadInvocation func() string // The start of an af command line to the same server.
	// serverFlags returns the flags that a person gave to name the server.
	serverFlags func() string
	process     cli.Process
	output      *cli.OutputFlags
	prompter    *cliprompt.Session
}

// build creates each module and adds its commands to root.
func build(root *cobra.Command, with shared) error {
	secrets, err := secretsafakt.New(secretsafakt.Deps{
		Client: with.client, Invocation: with.invocation,
		WorkloadInvocation: with.workloadInvocation, Process: with.process,
		Output: with.output, Prompter: with.prompter,
	})
	if err != nil {
		return fmt.Errorf("build the module secrets: %w", err)
	}

	secrets.RegisterCLI(root)

	models, err := modelsafakt.New(modelsafakt.Deps{
		Client: with.client, Process: with.process, Output: with.output,
	})
	if err != nil {
		return fmt.Errorf("build the module models: %w", err)
	}

	models.RegisterCLI(root)

	workloads, err := workloadsafakt.New(workloadsafakt.Deps{
		Client: with.client, Process: with.process, Output: with.output,
		Worker: worker, WorkerFolderVariable: workerFolderVariable, Terminal: terminal.Open,
		ServerFlags: with.serverFlags,
	})
	if err != nil {
		return fmt.Errorf("build the module workloads: %w", err)
	}

	workloads.RegisterCLI(root)

	agents, err := agentsafakt.New(agentsafakt.Deps{
		Client: with.client, Invocation: with.invocation,
		WorkloadInvocation: with.workloadInvocation, Process: with.process, Output: with.output,
	})
	if err != nil {
		return fmt.Errorf("build the module agents: %w", err)
	}

	agents.RegisterCLI(root)

	return nil
}
