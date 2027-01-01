// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// The patch of the workspace of an instance that started from a commit, which the
// supervisor takes after the main process's end and before the guest shuts down.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	// patchFile has the bytes of a whole patch, as they arrived.
	patchFile = "patch"
	// patchRecord says how the patch of the instance came out.
	patchRecord = "patch-result"
	// patchReserve is what a stop keeps after the patch, for the save and the power-off.
	patchReserve = 3 * time.Second
)

var (
	errNoGuest = errors.New("no guest was left to ask")
	errNoTime  = errors.New("the time for it was over")
)

// patchResult has the size and digest of the file of a whole patch, or why
// there's none.
type patchResult struct {
	ManagedInstance

	Size    *int64 `json:"size,omitempty"` // An empty patch has a size of 0.
	Digest  string `json:"digest,omitempty"`
	Failure string `json:"failure,omitempty"`
}

// hydrated keeps the commit that the workspace started with, which the patch is from.
func (r *recorder) hydrated(commit string) { r.commit = commit }

// takePatch gets the patch of an instance that started from a commit from guest,
// once, and records how it came out. A failure only goes to log, which may get
// the guest's words.
func (r *recorder) takePatch(stopping *halt, guest Session, log io.Writer) {
	if !r.patchDue() {
		return
	}

	size, digest, err := r.storePatch(stopping, guest)
	r.recordPatch(size, digest, err, log)
}

// missPatch records that an instance that started from a commit has no patch,
// unless its record is there, as when no guest is left to ask.
func (r *recorder) missPatch(log io.Writer) {
	if r.patchDue() {
		r.recordPatch(0, "", errNoGuest, log)
	}
}

// patchDue says, once, whether the record of a patch is to be made.
func (r *recorder) patchDue() bool {
	if r == nil || r.commit == "" || r.patched {
		return false
	}

	r.patched = true

	return true
}

func (r *recorder) recordPatch(size int64, digest string, failure error, log io.Writer) {
	result := patchResult{
		ManagedInstance: r.boot.ManagedInstance, Size: nil, Digest: "", Failure: "",
	}

	switch {
	case failure == nil:
		result.Size, result.Digest = &size, digest
	case errors.Is(failure, workloads.ErrPatchTooLarge):
		result.Failure = workloads.PatchTooLargeReason
	default:
		result.Failure = workloads.PatchMissingReason
	}

	if failure != nil {
		_, _ = fmt.Fprintln(log, "no patch of the workspace:", strconv.Quote(failure.Error()))
	}

	err := writeRecord(r.writer, r.dir, patchRecord, result)
	if err != nil {
		_, _ = fmt.Fprintln(log, "record the patch:", err)
	}
}

// storePatch makes the file of the patch, if a whole one arrives within the
// limits, and returns the size and digest of what it wrote. The bytes go to a
// file of another name first, so that the patch is never there in part.
func (r *recorder) storePatch(stopping *halt, guest Session) (int64, string, error) {
	file, err := os.CreateTemp(r.dir, patchFile+".*") // Private, as 0600.
	if err != nil {
		return 0, "", errors.Join(err)
	}

	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name()) // Nothing is there after the rename.
	}()

	out := &patchWriter{file: file, sum: sha256.New(), size: 0, over: false}

	err = r.askPatch(stopping, guest, out)
	if out.over {
		err = workloads.ErrPatchTooLarge
	}

	if err == nil {
		err = errors.Join(file.Sync(), file.Close())
	}

	path := filepath.Join(r.dir, patchFile)
	if err == nil {
		err = os.Rename(file.Name(), path)
	}

	if err == nil {
		err = r.writer.Keep(path) // A failed sync of the folder removes it again.
	}

	if err != nil {
		return 0, "", errors.Join(err)
	}

	return out.size, "sha256:" + hex.EncodeToString(out.sum.Sum(nil)), nil
}

// askPatch has the guest write the patch to out, within the time of a patch and
// of a stop. A patch that's there only after that doesn't count.
func (r *recorder) askPatch(stopping *halt, guest Session, out io.Writer) error {
	ctx, cancel := context.WithTimeout(stopping.forced, workloads.PatchLimit)
	defer cancel()

	go func() {
		select {
		case <-stopping.lapsed:
			cancel()
		case <-ctx.Done():
		}
	}()

	if stopping.isLapsed() || ctx.Err() != nil {
		return errNoTime
	}

	err := guest.Patch(ctx, r.commit, out)
	if stopping.isLapsed() || ctx.Err() != nil {
		return errors.Join(errNoTime, err)
	}

	return errors.Join(err)
}

func (h *halt) isLapsed() bool {
	select {
	case <-h.lapsed:
		return true
	default:
		return false
	}
}

// patchWriter counts and hashes what it writes to file, and takes no byte past
// the limit of a patch.
type patchWriter struct {
	file io.Writer
	sum  hash.Hash
	size int64
	over bool
}

func (w *patchWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > workloads.MaxPatch-w.size {
		w.over = true

		return 0, workloads.ErrPatchTooLarge
	}

	count, err := w.file.Write(data)
	w.size += int64(count)
	_, _ = w.sum.Write(data[:count]) // A hash never fails.

	return count, errors.Join(err)
}
