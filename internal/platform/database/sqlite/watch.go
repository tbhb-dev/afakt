// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
)

const fileCheckInterval = 5 * time.Second

var (
	errFileGone = errors.New(
		"someone deleted or replaced this file, so stop the server and start it again",
	)
	errUnknownFile = errors.New("the system doesn't say which file this is")
)

var _ error = (*fs.PathError)(nil)

type watchedFile struct {
	path    string
	own     fs.FileInfo
	trouble string    //exhaustruct:optional // The last error that the check reported.
	since   time.Time //exhaustruct:optional // When the trouble began.
}

// FileWatch looks for the original SQLite database file and its server lock.
type FileWatch struct {
	log   *slog.Logger
	mu    sync.Mutex
	files [2]watchedFile
	stop  context.CancelFunc
	done  chan struct{}
}

// WatchFiles captures both files before watching them, until ctx ends or Stop
// is called. The caller must have opened the database and taken the lock.
func WatchFiles(
	ctx context.Context, log *slog.Logger, dbPath, lockPath string,
) (*FileWatch, error) {
	var files [2]watchedFile

	for index, path := range [2]string{dbPath, lockPath} {
		info, err := identify(path)
		if err != nil {
			return nil, fmt.Errorf("watch database files: check %s: %w", filepath.Base(path), err)
		}

		files[index] = watchedFile{path: path, own: info}
	}

	ctx, stop := context.WithCancel(ctx)
	watch := &FileWatch{
		log:   log,
		files: files,
		stop:  stop,
		done:  make(chan struct{}),
		mu:    sync.Mutex{},
	}

	go watch.run(ctx)

	return watch, nil
}

// Stop ends the watch and waits for its background checks.
func (w *FileWatch) Stop() {
	w.stop()
	<-w.done
}

// Present checks that both paths still lead to the original files and logs changes.
func (w *FileWatch) Present(ctx context.Context) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	all := true

	for i := range w.files {
		if ctx.Err() != nil {
			return false
		}

		file := &w.files[i]
		err := file.look()
		w.note(ctx, file, err)
		all = all && err == nil
	}

	return all
}

func (w *FileWatch) run(ctx context.Context) {
	defer close(w.done)

	ticker := time.NewTicker(fileCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.Present(ctx)
		}
	}
}

func (f *watchedFile) look() error {
	info, err := identify(f.path)

	switch {
	case errors.Is(err, fs.ErrNotExist), err == nil && !os.SameFile(f.own, info):
		return errFileGone
	case err != nil:
		return fmt.Errorf("can't check this file: %w", err)
	}

	return nil
}

// identify uses Stat since opening and closing the database might drop SQLite's
// locks. Strip the path from errors that can reach the log.
func identify(path string) (fs.FileInfo, error) {
	info, err := os.Stat(path)
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		return nil, failed.Err
	}

	// On Windows the first comparison loads the file identity from its path.
	if err == nil && !os.SameFile(info, info) {
		return nil, errUnknownFile
	}

	return info, err
}

func (w *FileWatch) note(ctx context.Context, file *watchedFile, err error) {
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
		w.log.ErrorContext(ctx, "server not ready", "file", name, "error", err)

		return
	}

	faults.LogReporter{Log: w.log}.Report(ctx, faults.Report{
		Fault: faults.ServerFolderDeleted(), Subject: name, State: state,
		Since: file.since, Tries: 0, LastError: trouble, Source: "database",
	})
}
