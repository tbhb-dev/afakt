// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
)

// command is a mode of the program other than supervising a workload.
type command func(ctx context.Context, args []string) error

// Run runs the command that args start with, or else supervises one workload.
func Run(ctx context.Context, args []string) error {
	if len(args) > 0 {
		if run, ok := commands()[args[0]]; ok {
			return run(ctx, args[1:])
		}
	}

	err := vmprovider.Serve()
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}
