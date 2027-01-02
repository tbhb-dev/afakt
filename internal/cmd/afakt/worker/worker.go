// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker groups worker commands.
package worker

import (
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/cordon"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/label"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/list"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/remove"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/start"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker/uncordon"
)

// NewCmdWorker registers the worker commands. Without one of them, it starts a worker.
func NewCmdWorker(deps factory.Factory) *cobra.Command {
	cmd := start.NewCmdStart(deps.StartWorker)
	cmd.Use = "worker"
	cmd.AddCommand(start.NewCmdStart(deps.StartWorker))
	cmd.AddCommand(list.NewCmdList(deps, time.Now, list.Run))
	cmd.AddCommand(remove.NewCmdRemove(deps, remove.Run))
	cmd.AddCommand(label.NewCmdLabel(deps, label.Run))
	cmd.AddCommand(cordon.NewCmdCordon(deps, cordon.Run))
	cmd.AddCommand(uncordon.NewCmdUncordon(deps, uncordon.Run))

	return cmd
}
