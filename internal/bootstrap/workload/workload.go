// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"runtime"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
)

var errCommand = errors.New("this operating system has no such command")

// command is a mode of the program other than supervising a workload.
type command func(ctx context.Context, args []string) error

// Run runs the command that args start with, or else supervises one workload.
func Run(ctx context.Context, args []string) error {
	var run command

	if len(args) > 0 {
		var ok bool

		run, ok = commands()[args[0]]
		if !ok {
			return fmt.Errorf("%w: %q", errCommand, args[0])
		}
	}

	err := checkArch(runtime.GOARCH)
	if err != nil {
		return err
	}

	if run != nil {
		return run(ctx, args[1:])
	}

	err = vmprovider.Serve()
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}
