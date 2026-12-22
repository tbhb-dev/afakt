// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmsandbox"
)

var errLaunchUsage = errors.New(
	"usage: afakt-workload launch-hypervisor BINARY IMAGES DISKS SOCKETS [ARG...]",
)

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
