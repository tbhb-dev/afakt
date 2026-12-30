// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Command launcher has the two modes of the sandbox's launcher, for the tests
// that run it where a workload runs afakt-workload.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/linux/vmsandbox"
)

var errUsage = errors.New(
	"usage: launcher launch-hypervisor BINARY IMAGES DISKS SOCKETS [ARG...] | confine-hypervisor [ARG...]",
)

func main() {
	// It returns only when nothing started.
	_, _ = fmt.Fprintln(os.Stderr, run(context.Background(), os.Args[1:]))

	os.Exit(1)
}

func run(ctx context.Context, args []string) error {
	// The mode's name and four paths.
	const launch = 5

	switch {
	case len(args) >= launch && args[0] == "launch-hypervisor":
		return fmt.Errorf("launch the hypervisor: %w", vmsandbox.LaunchHypervisor(ctx,
			vmsandbox.HypervisorPaths{
				Binary: args[1], Images: args[2], Disks: args[3], Sockets: args[4],
			}, args[launch:]))
	case len(args) > 0 && args[0] == "confine-hypervisor":
		return fmt.Errorf("confine the hypervisor: %w", vmsandbox.ConfineHypervisor(args[1:]))
	default:
		return errUsage
	}
}
