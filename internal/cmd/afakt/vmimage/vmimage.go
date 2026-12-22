// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vmimage groups the VM image commands.
package vmimage

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/vmimage/list"
	"go.tbhb.dev/afakt/internal/cmd/afakt/vmimage/view"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdVMImage builds the VM image command group.
func NewCmdVMImage(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "vmimage", "Manage the VM images on this machine"
	cmd.Long = cmd.Short + ".\n\nA VM image is the kernel and its system that a workload boots. " +
		"Container images,\nsuch as Alpine, aren't part of this group."
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(list.NewCmdList(deps, list.Run), view.NewCmdView(deps, view.Run))

	return cmd
}
