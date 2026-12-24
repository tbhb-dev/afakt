// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package start starts the afakt server.
package start

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
)

// NewCmdStart resolves explicit flags before running the server.
func NewCmdStart(deps factory.Factory, run service.Runner) *cobra.Command {
	return service.NewCmdStart("start", service.Server,
		service.Configured(service.ServerPort, deps.Version, deps.Streams, run))
}
