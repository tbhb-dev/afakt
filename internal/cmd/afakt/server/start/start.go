// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package start starts the afakt server.
package start

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
)

// NewCmdStart checks the options and passes them on to the server's program.
func NewCmdStart(deps factory.Factory) *cobra.Command {
	return service.NewCmdStart("start", service.Server, deps.StartServer)
}
