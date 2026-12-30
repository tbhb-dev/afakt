// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health

// A server needs files in place: its database, the lock on it, and its sockets. Someone
// can delete or replace one while the server has it open, and the server itself then
// notices nothing. Files watches them, and a program adds a check of readiness for them.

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

	"go.tbhb.dev/afakt/internal/platform/faults"
	healthfaults "go.tbhb.dev/afakt/internal/platform/health/faults"
)

// Database is the name of the check in /readyz that watches the database and the lock on it.
const Database = "database"

// Tells the errortype analyzer that this error is a pointer.
var _ error = (*fs.PathError)(nil)

var (
	errFileGone = errors.New("someone deleted or replaced this file, " +
		"so stop the server and start it again")
	errUnknownFile = errors.New("the system doesn't say which file this is")
)

// file is one that the server needs at path for as long as it runs.
type file struct {
	check, path string
	own         fs.FileInfo
	lost        faults.Fault // What it means that the file is gone.
	trouble     string       //exhaustruct:optional // What the last look found, or nothing.
	since       time.Time    //exhaustruct:optional // When the trouble began.
}

// look returns nil only if whoever opens the path now gets the server's own file.
func (f *file) look() error {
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

// Files are the files that the server needs. It only looks at them, and logs each
// change once.
type Files struct {
	log   *slog.Logger
	mutex sync.Mutex // Held during a look, so that two at once log a change once.
	files []*file    // Complete before the first look.
}

// NewFiles logs nothing without a log.
func NewFiles(log *slog.Logger) *Files {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}

	return &Files{log: log, mutex: sync.Mutex{}, files: nil}
}

// ForDatabase returns the files of a server's own database: the file at dbPath, and the
// lock at lockPath if there is one. Both files must exist. With PostgreSQL,
// dbPath is empty and there are no database files to watch.
func ForDatabase(log *slog.Logger, dbPath, lockPath string) (*Files, error) {
	files := NewFiles(log)
	if dbPath == "" {
		return files, nil
	}

	err := files.Add(Database, dbPath)
	if err == nil && lockPath != "" {
		err = files.Add(Database, lockPath)
	}

	if err != nil {
		return nil, fmt.Errorf("watch the database's files: %w", err)
	}

	return files, nil
}

// Add takes the file that's at path now as the server's own. A loss of it is the fault
// server-folder-deleted.
func (o *Files) Add(check, path string) error {
	return o.AddAs(check, path, healthfaults.ServerFolderDeleted)
}

// AddAs is Add for a file whose loss is a fault of its own, which the module that needs
// the file declares.
func (o *Files) AddAs(check, path string, lost faults.Fault) error {
	info, err := identify(path)
	if err != nil {
		return fmt.Errorf("check %s: %w", filepath.Base(path), err)
	}

	o.files = append(o.files, &file{check: check, path: path, own: info, lost: lost})

	return nil
}

// Present says whether each file of these checks is there and still the server's own.
// Without checks, it looks at every file. It's false once service ends, because a server
// that stops deletes its own socket.
func (o *Files) Present(service context.Context, checks ...string) bool {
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

// Watch looks at every file each interval until service ends.
func (o *Files) Watch(service context.Context, interval time.Duration) {
	for tick := time.Tick(interval); ; {
		select {
		case <-service.Done():
			return
		case <-tick:
			o.Present(service)
		}
	}
}

// note logs what a look found if the last look found something else.
func (o *Files) note(ctx context.Context, file *file, err error) {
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

	faults.LogReporter{Log: o.log}.Report(ctx, faults.Report{
		Fault: file.lost, Subject: name, State: state,
		Since: file.since, Tries: 0, LastError: trouble, Source: file.check,
	})
}
