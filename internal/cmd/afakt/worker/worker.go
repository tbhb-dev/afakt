// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker groups worker commands.
package worker

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/start"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
)

// NewCmdWorker registers the worker commands.
func NewCmdWorker(handle service.Handler) *cobra.Command {
	cmd := start.NewCmdStart(handle)
	cmd.Use = "worker"
	cmd.AddCommand(start.NewCmdStart(handle))

	return cmd
}
