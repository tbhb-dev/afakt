// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-workload owns one workload for its lifetime.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
)

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		_, _ = os.Stdout.WriteString(version + "\n")

		return
	}

	err := run(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
}

var errLaunchUsage = errors.New(
	"usage: afakt-workload launch-hypervisor BINARY IMAGES DISKS SOCKETS [ARG...]",
)

func run(args []string) error {
	const paths = 4

	switch {
	case len(args) > 0 && args[0] == "launch-hypervisor":
		args = args[1:]
		if len(args) < paths {
			return errLaunchUsage
		}

		err := vmprovider.LaunchHypervisor(context.Background(), vmprovider.HypervisorPaths{
			Binary: args[0], Images: args[1], Disks: args[2], Sockets: args[3],
		}, args[paths:])

		return fmt.Errorf("launch the hypervisor: %w", err)
	case len(args) > 0 && args[0] == "confine-hypervisor":
		return fmt.Errorf("confine the hypervisor: %w", vmprovider.ConfineHypervisor(args[1:]))
	default:
		err := vmprovider.Serve()
		if err != nil {
			return fmt.Errorf("serve: %w", err)
		}

		return nil
	}
}
