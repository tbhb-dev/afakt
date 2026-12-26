// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package watchdogrecord keeps the watchdog's record in a file, for one check at a time.
package watchdogrecord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/domain/watchdog"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

var errEmpty = errors.New("it has no state")

// Tells the errortype analyzer that syscall.Errno is compared by value.
var _ error = syscall.Errno(0)

// File is the record in a folder. Between Lock and Unlock, one check has it alone. No
// method looks at its context: a check whose time is up still has to correct the record.
type File struct {
	folder string
	lock   files.Lock
}

// New returns the record in the folder.
func New(folder string) *File { return &File{folder, nil} }

// Lock takes the record for this check. While another check has it, the error is
// [watchdog.ErrBusy].
func (f *File) Lock(context.Context) error {
	lock := path(f.folder) + ".lock"

	err := atomicfile.Create(lock)
	if err != nil {
		return err //nolint:wrapcheck // Has the path.
	}

	f.lock, err = host.New().TryLock(lock, files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		return watchdog.ErrBusy
	}

	if err != nil {
		return err //nolint:wrapcheck // Has the path.
	}

	removeLeftovers(f.folder)

	return nil
}

// Unlock lets the next check have the record.
func (f *File) Unlock(context.Context) { _ = f.lock.Unlock() }

func path(folder string) string { return filepath.Join(folder, "watchdog.json") }

// removeLeftovers deletes the new records of checks that ended halfway. Another
// program, such as the server, may still write a file that's less than an hour old.
func removeLeftovers(folder string) {
	paths, _ := filepath.Glob(filepath.Join(folder, ".new-*"))
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err == nil && time.Since(info.ModTime()) > time.Hour {
			_ = os.Remove(path)
		}
	}
}

// Load returns the last check's record, or an empty one if there was no check. The error
// for a damaged one is a [*watchdog.RecordError].
func (f *File) Load(context.Context) (watchdog.Record, error) {
	var record, none watchdog.Record

	data, err := os.ReadFile(path(f.folder))
	if errors.Is(err, os.ErrNotExist) {
		return none, nil
	}

	if err != nil {
		return none, fmt.Errorf("read the record: %w", err)
	}

	err = json.Unmarshal(data, &record)
	if err == nil && record.State == "" { // Such as null, which is no error.
		err = errEmpty
	}

	if err != nil {
		return none, &watchdog.RecordError{Reason: err.Error(), Damaged: true, Err: err}
	}

	return record, nil
}

// Save replaces the record. If it fails, the earlier one is still there, and the error is a
// [*watchdog.RecordError].
func (f *File) Save(_ context.Context, record watchdog.Record) error {
	data, _ := json.Marshal(record) //nolint:errchkjson // Only strings, numbers and times.

	err := atomicfile.Replace(path(f.folder), data)
	if err == nil {
		return nil
	}

	reason := "file replacement failed"
	if errors.Is(err, io.ErrShortWrite) {
		reason = io.ErrShortWrite.Error()
	}

	if errno, ok := errors.AsType[syscall.Errno](err); ok {
		reason = errno.Error()
	}

	return &watchdog.RecordError{
		Reason: reason, Damaged: false, Err: fmt.Errorf("write the record: %w", err),
	}
}
