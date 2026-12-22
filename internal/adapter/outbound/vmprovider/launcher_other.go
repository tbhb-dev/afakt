// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !linux

package vmprovider

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// HypervisorPaths identifies host paths for one hypervisor process on Linux.
type HypervisorPaths struct {
	Binary  string
	Images  string
	Disks   string
	Sockets string
}

// LaunchHypervisor reports that only Linux has the launcher.
func LaunchHypervisor(context.Context, HypervisorPaths, []string) error {
	return workload.ErrUnsupported
}

// ConfineHypervisor reports that only Linux has the launcher.
func ConfineHypervisor([]string) error { return workload.ErrUnsupported }
