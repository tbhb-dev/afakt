// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import "errors"

// ErrImageNotResolved means that nobody has looked up the digest of the start's
// image, so no worker may boot it.
var ErrImageNotResolved = errors.New("the start's image has no digest")

// Preparation is what a worker needs to prepare a start before it claims it. It
// has no command, environment, input, folder or credential.
type Preparation struct {
	// WorkloadID names the workload of the start.
	WorkloadID string
	// Image is the reference as the workload's caller wrote it, and ImageDigest
	// what it has to resolve to.
	Image, ImageDigest string
	VCPUs              int
	// Memory is the size of the guest with its unit, as in 8GiB.
	Memory string
	// WorkspaceBytes and ScratchBytes are the sizes of the writable disks. The
	// server's store leaves them zero, and its answer has the sizes of every job.
	WorkspaceBytes, ScratchBytes int64
}
