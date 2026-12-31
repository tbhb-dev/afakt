// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af registers workflow commands with af.
package af

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workflows/internal/cli/af/workflows"
)

// RegisterCLI adds the workflow command group to root.
func RegisterCLI(root *cobra.Command) {
	root.AddCommand(workflows.NewCmdWorkflows())
}
