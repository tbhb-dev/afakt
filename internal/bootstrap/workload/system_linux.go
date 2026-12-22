// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmsandbox"
)

var (
	errNoDriver    = errors.New("afakt-workload has no VM driver for this architecture yet")
	errLaunchUsage = errors.New(
		"usage: afakt-workload launch-hypervisor BINARY IMAGES DISKS SOCKETS [ARG...]",
	)
)

// checkArch refuses an architecture that no driver is offered for.
func checkArch(goarch string) error {
	if goarch == "arm64" {
		return fmt.Errorf("linux/%s: %w", goarch, errNoDriver)
	}

	return nil
}

func commands() map[string]command {
	return map[string]command{
		"launch-hypervisor":  launchHypervisor,
		"confine-hypervisor": confineHypervisor,
	}
}

func launchHypervisor(ctx context.Context, args []string) error {
	const paths = 4

	if len(args) < paths {
		return errLaunchUsage
	}

	err := vmsandbox.LaunchHypervisor(ctx, vmsandbox.HypervisorPaths{
		Binary: args[0], Images: args[1], Disks: args[2], Sockets: args[3],
	}, args[paths:])

	return fmt.Errorf("launch the hypervisor: %w", err)
}

func confineHypervisor(_ context.Context, args []string) error {
	return fmt.Errorf("confine the hypervisor: %w", vmsandbox.ConfineHypervisor(args))
}
