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

// MaxPatchSize is the largest workspace patch that the server stores.
const MaxPatchSize = 8 << 20

// PatchFailure says why an instance has no stored patch.
type PatchFailure string

// The failures that explain why an instance has no stored patch.
const (
	PatchTooLarge PatchFailure = "patch-too-large"
	PatchMissing  PatchFailure = "patch-missing"
)

// PatchRef names the stored patch of an instance.
type PatchRef struct {
	Size   int64
	Digest string
}

// InstancePatch says what became of an instance's workspace patch. At most one
// of Stored and Failure is set. The zero value means none: neither a stored
// patch nor a failure.
type InstancePatch struct {
	//exhaustruct:optional
	Stored *PatchRef
	//exhaustruct:optional
	Failure PatchFailure
}

// PatchUpload is a workspace patch as a worker sends it, with the claim that
// lets the worker send it.
type PatchUpload struct {
	Claim

	Digest string
}

// StoredPatch is a stored patch of an instance and the object that has its bytes.
type StoredPatch struct {
	Size                   int64
	Digest                 string
	ObjectName, ObjectNUID string
}
