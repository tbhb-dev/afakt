// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package start starts the afakt worker.
package start

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
)

// NewCmdStart resolves explicit flags before running the worker.
func NewCmdStart(deps factory.Factory, run service.Runner) *cobra.Command {
	return service.NewCmdStart("start", service.Worker,
		service.Configured(service.WorkerPort, deps.Version, deps.Streams, run))
}
