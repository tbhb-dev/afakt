// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package start starts the afakt worker.
package start

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
)

// NewCmdStart resolves explicit flags before running the worker.
func NewCmdStart(deps factory.Factory, run factory.Runner) *cobra.Command {
	return deps.Start("worker", factory.WorkerPort, run)
}
