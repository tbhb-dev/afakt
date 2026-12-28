// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Boot starts one new workload, in the folders that were set when it was opened.
type Boot interface {
	// Prepare finds the supervisor, and makes the folders and disks that a workload
	// needs.
	Prepare(ctx context.Context) (Disk, error)
	// Resolve returns the reference of image, or of the default image without one.
	Resolve(ctx context.Context, image string) (string, error)
	// Launch boots a workload that outlives this command.
	Launch(ctx context.Context, start Start) (port.Guest, error)
	// Run boots a workload for a command that waits for its main process.
	Run(ctx context.Context, start Start) (Attached, error)
}

// Disk is the one that holds the workloads.
type Disk struct {
	Folder   string // It has the files of each workload.
	Template string // The file that each new workspace is a copy of.
}

// Start describes a new workload.
type Start struct {
	Spec    workload.WorkloadSpec
	Profile string // The LLM profile. Empty means none.

	// Remove is for Run: the workload goes when the command does.
	Remove bool
	// Worker is for Run: the name of the worker that runs it. Empty means none.
	Worker string
}
