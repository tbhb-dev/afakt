// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

const (
	// MinDiskSize is the smallest writable disk size in bytes.
	MinDiskSize = 2 << 30
	// MaxDiskSize is the largest writable disk size in bytes.
	MaxDiskSize = 1 << 40

	workspaceSize = 32 << 30
	homeSize      = 16 << 30
	scratchSize   = 64 << 30
)

// DiskSizes holds the logical sizes in bytes of a workload's writable disks.
type DiskSizes struct {
	Workspace int64
	Home      int64
	Scratch   int64
}

// DefaultDiskSizes returns the sizes for a workload with no disk options.
func DefaultDiskSizes() DiskSizes {
	return DiskSizes{Workspace: workspaceSize, Home: homeSize, Scratch: scratchSize}
}
