// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import "errors"

// The limit of the patch of a workspace, and why there's none over it.
const (
	// MaxPatch is the most bytes of a patch.
	MaxPatch = 8 << 20

	PatchTooLargeReason = "PatchTooLarge"
)

// ErrPatchTooLarge is a patch of more than [MaxPatch] bytes.
var ErrPatchTooLarge = errors.New("the patch is over its limit")
