// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/driver/hypervisor"
	"go.tbhb.dev/afakt/internal/driver/hypervisor/host"
	"go.tbhb.dev/afakt/internal/support/program"
)

var errCommand = errors.New("unknown command")

// knownCommands says which commands this operating system has.
func knownCommands() string {
	names := slices.Sorted(maps.Keys(host.Commands()))
	if len(names) == 0 {
		return "this operating system has no commands"
	}

	return "the commands are " + strings.Join(names, ", ")
}

// Run runs the command that args start with, or else supervises one workload.
func Run(ctx context.Context, args []string) error {
	var run hypervisor.Command

	if len(args) > 0 {
		var ok bool

		run, ok = host.Commands()[args[0]]
		if !ok {
			return fmt.Errorf("%w %q: %s", errCommand, args[0], knownCommands())
		}

		return run(ctx, args[1:])
	}

	launcher, err := program.Find("afakt-workload")
	if err != nil {
		return errors.Join(err)
	}

	//nolint:contextcheck // A supervisor outlasts whoever starts it, and has its own signals.
	err = vmprovider.Serve(
		vmprovider.Connect{Local: ConnectPublic, Model: ConnectModel},
		func(dir string) port.VMDriver { return host.New(launcher, dir) },
	)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}
