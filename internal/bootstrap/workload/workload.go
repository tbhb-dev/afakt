// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
)

var errCommand = errors.New("unknown command")

// command is a mode of the program other than supervising a workload.
type command func(ctx context.Context, args []string) error

// knownCommands says which commands this operating system has.
func knownCommands() string {
	names := slices.Sorted(maps.Keys(commands()))
	if len(names) == 0 {
		return "this operating system has no commands"
	}

	return "the commands are " + strings.Join(names, ", ")
}

// Run runs the command that args start with, or else supervises one workload.
func Run(ctx context.Context, args []string) error {
	var run command

	if len(args) > 0 {
		var ok bool

		run, ok = commands()[args[0]]
		if !ok {
			return fmt.Errorf("%w %q: %s", errCommand, args[0], knownCommands())
		}
	}

	err := checkArch(runtime.GOARCH)
	if err != nil {
		return err
	}

	if run != nil {
		return run(ctx, args[1:])
	}

	err = vmprovider.Serve(vmprovider.Connect{Local: ConnectPublic, Model: ConnectModel})
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}
