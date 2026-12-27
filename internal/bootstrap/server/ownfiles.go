// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/support/faults"
)

// The names of the checks in /readyz.
const databaseCheck, socketCheck, modelCheck = "database", "socket", "model_socket"

// Tells the errortype analyzer that this error is a pointer.
var _ error = (*fs.PathError)(nil)

var (
	errFileGone = errors.New("someone deleted or replaced this file, " +
		"so stop the server and start it again")
	errUnknownFile = errors.New("the system doesn't say which file this is")
)

// ownFile is a file that the server needs at path for as long as it runs.
type ownFile struct {
	check, path string
	own         fs.FileInfo
	trouble     string    //exhaustruct:optional // What the last look found, or nothing.
	since       time.Time //exhaustruct:optional // When the trouble began.
}

// look returns nil only if whoever opens the path now gets the server's own file.
func (f *ownFile) look() error {
	info, err := identify(f.path)

	switch {
	case errors.Is(err, fs.ErrNotExist), err == nil && !os.SameFile(f.own, info):
		return errFileGone
	case err != nil:
		return fmt.Errorf("can't check this file: %w", err)
	}

	return nil
}

// identify returns the file that path leads to. It never opens the file, because
// closing it again would drop SQLite's locks on it. Its errors have no path, because logs
// don't contain paths.
func identify(path string) (fs.FileInfo, error) {
	info, err := os.Stat(path)
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		return nil, failed.Err
	}

	// Windows looks up which file it is only at the first comparison, and by its path. A
	// later one could already find another file there.
	if err == nil && !os.SameFile(info, info) {
		err = errUnknownFile
	}

	return info, err
}

// ownFiles are the files that the server needs. It only looks at them, and logs each
// change once.
type ownFiles struct {
	log   *slog.Logger
	mutex sync.Mutex // Held during a look, so that two at once log a change once.
	files []*ownFile // Complete before the first look.
}

// newOwnFiles logs nothing without a log.
func newOwnFiles(log *slog.Logger) *ownFiles {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}

	return &ownFiles{log: log, mutex: sync.Mutex{}, files: nil}
}

// add takes the file that's at path now as the server's own.
func (o *ownFiles) add(check, path string) error {
	info, err := identify(path)
	if err != nil {
		return fmt.Errorf("check %s: %w", filepath.Base(path), err)
	}

	o.files = append(o.files, &ownFile{check: check, path: path, own: info})

	return nil
}

// present says whether each file of these checks is there and still the server's own.
// Without checks, it looks at every file. It's false once service ends, because a server
// that stops deletes its own socket.
func (o *ownFiles) present(service context.Context, checks ...string) bool {
	o.mutex.Lock()
	defer o.mutex.Unlock()

	all := true

	for _, file := range o.files {
		if len(checks) > 0 && !slices.Contains(checks, file.check) {
			continue
		}

		err := file.look()

		if service.Err() != nil {
			return false
		}

		o.note(service, file, err)

		all = all && err == nil
	}

	return all
}

// note logs what a look found if the last look found something else.
func (o *ownFiles) note(ctx context.Context, file *ownFile, err error) {
	trouble := ""
	if err != nil {
		trouble = err.Error()
	}

	if trouble == file.trouble {
		return
	}

	if file.trouble == "" {
		file.since = time.Now()
	}

	file.trouble = trouble
	name, state := filepath.Base(file.path), faults.Unresolved

	switch {
	case err == nil:
		state = faults.Ended
	case !errors.Is(err, errFileGone):
		// Nobody knows yet whether it's this fault.
		o.log.ErrorContext(ctx, "server not ready", "file", name, "error", err)

		return
	}

	fault := faults.ServerFolderDeleted
	if file.check == modelCheck {
		fault = faults.ModelSocketMissing
	}

	faults.LogReporter{Log: o.log}.Report(ctx, faults.Report{
		Fault: fault, Subject: name, State: state,
		Since: file.since, Tries: 0, LastError: trouble, Source: file.check,
	})
}

// watch looks at every file each interval until service ends.
func (o *ownFiles) watch(service context.Context, interval time.Duration) {
	for tick := time.Tick(interval); ; {
		select {
		case <-service.Done():
			return
		case <-tick:
			o.present(service)
		}
	}
}
