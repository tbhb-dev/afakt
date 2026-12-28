// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package factory

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// AddDisks registers the writable disk sizes. Call it after [RequireLocal].
func AddDisks(cmd *cobra.Command) *workload.DiskSizes {
	values := cmd.Flags().
		StringArray("disk", nil, "Set a disk size (workspace or scratch, NAME=SIZE)")
	sizes := new(workload.DiskSizes)
	before := cmd.PreRunE
	cmd.PreRunE = func(command *cobra.Command, args []string) error {
		err := before(command, args)
		if err != nil {
			return err
		}

		parsed, err := workload.ParseDisks(*values)
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		*sizes = parsed

		return nil
	}

	return sizes
}
