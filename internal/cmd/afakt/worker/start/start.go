// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package start starts the afakt worker.
package start

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmdutil/service"
)

// NewCmdStart checks the options and passes them on to the worker's program.
func NewCmdStart(handle service.Handler) *cobra.Command {
	return service.NewCmdStart("start", service.Worker, handle)
}
