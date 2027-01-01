// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"errors"
	"time"
)

// The limits of the patch of a workspace at the end of an instance, and why
// there's none.
const (
	// MaxPatch is the most bytes of a patch.
	MaxPatch = 8 << 20
	// PatchLimit is the longest that the supervisor waits for a patch.
	PatchLimit = time.Minute

	PatchTooLargeReason = "PatchTooLarge"
	PatchMissingReason  = "PatchMissing"
)

// ErrPatchTooLarge is a patch of more than [MaxPatch] bytes.
var ErrPatchTooLarge = errors.New("the patch is over its limit")
