// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker groups worker commands.
package worker

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/start"
)

// NewCmdWorker registers the worker commands.
func NewCmdWorker(deps factory.Factory) *cobra.Command {
	cmd := start.NewCmdStart(deps, deps.WorkerRun)
	cmd.Use = "worker"
	cmd.AddCommand(start.NewCmdStart(deps, deps.WorkerRun))

	return cmd
}
