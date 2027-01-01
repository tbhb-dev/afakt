// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// The supervisor of an instance leaves the patch of its workspace in its folder, and
// a record of how the patch came out. The worker sends the patch, and reads both.

import (
	"errors"
	"io"
	"io/fs"
	"os"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// The files of a patch, in the folder of its instance.
const (
	keptPatchFile   = "patch"
	keptPatchRecord = "patch-result"
)

// keptPatchResult has the size and digest of a whole patch, or why there's none.
type keptPatchResult struct {
	ManagedInstance

	Size    *int64 `json:"size,omitempty"` // An empty patch has a size of 0.
	Digest  string `json:"digest,omitempty"`
	Failure string `json:"failure,omitempty"`
}

// Patch reads what the supervisor of an instance has left of its patch. A record or
// a file that's wrong for good counts as a missing patch. An error is one that a
// later read may not have.
func (p Provider) Patch(instance workloads.Folder) (workloads.KeptPatch, error) {
	var record keptPatchResult

	owner, err := instanceOf(instance)
	if err != nil {
		return workloads.KeptPatch{}, err
	}

	found, err := readRecord(instance.Dir, keptPatchRecord, &record)
	if !found {
		return workloads.KeptPatch{}, err
	}

	failure := record.failure(owner, err)
	if failure != "" {
		return workloads.KeptPatch{Failure: failure}, nil
	}

	data, whole, err := readPatch(instance.Dir)
	if err != nil {
		return workloads.KeptPatch{}, err
	}

	if !whole || int64(len(data)) != *record.Size || domain.Digest(data) != record.Digest {
		return workloads.KeptPatch{Failure: workloads.PatchMissing}, nil
	}

	return workloads.KeptPatch{Data: data, Digest: record.Digest}, nil
}

// failure says by the record alone why there's no patch to send. It's empty for the
// record of a whole patch. unread is why the record can't be decoded, if it can't.
func (r keptPatchResult) failure(owner ManagedInstance, unread error) workloads.PatchFailure {
	switch {
	case unread != nil || r.ManagedInstance != owner:
		return workloads.PatchMissing
	case r.Failure == "PatchTooLarge":
		return workloads.PatchTooLarge
	case r.Failure != "" || r.Size == nil:
		return workloads.PatchMissing
	default:
		return ""
	}
}

// readPatch reads the file of the patch in dir. It's false without a regular file
// within the limit of a patch.
func readPatch(dir string) ([]byte, bool, error) {
	folder, err := os.OpenRoot(dir)
	if err != nil {
		return nil, false, errors.Join(err)
	}

	defer func() { _ = folder.Close() }()

	info, err := folder.Lstat(keptPatchFile)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, errors.Join(err)
	case !info.Mode().IsRegular() || info.Size() > workloads.MaxPatchSize:
		return nil, false, nil
	}

	file, err := folder.Open(keptPatchFile)
	if err != nil {
		return nil, false, errors.Join(err)
	}

	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, workloads.MaxPatchSize+1))

	return data, len(data) <= workloads.MaxPatchSize, errors.Join(err)
}
