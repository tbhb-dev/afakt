// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package stackdump keeps files that say what each goroutine of a program was doing.
// They have only names and lines from its code, and no value from its memory, because
// that can be a secret.
package stackdump

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"time"
)

// How many earlier dumps stay beside a new one, and the mode of a file for this user only.
const keep, private = 4, 0o600

var pattern = regexp.MustCompile(`^server-dump-\d{8}T\d{6}Z(-\d+)?\.txt$`)

// Open creates an empty file for the dumps of a server that starts now. A server that
// has run out of file descriptors couldn't do it later. Before that, it deletes the
// files that stayed empty, and all but the newest four others.
func Open(folder string, now time.Time) (*os.File, error) {
	kept := 0

	for _, dump := range list(folder) {
		if dump.Size() > 0 && kept < keep {
			kept++

			continue
		}

		// One that can't be deleted is no reason to go without a dump.
		_ = os.Remove(filepath.Join(folder, dump.Name()))
	}

	name := filepath.Join(folder, "server-dump-"+now.UTC().Format("20060102T150405Z"))
	for path, next := name+".txt", 2; ; next++ {
		//nolint:gosec // The server's own folder.
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, private)
		if !errors.Is(err, os.ErrExist) {
			return file, err //nolint:wrapcheck // Has the path.
		}

		path = fmt.Sprintf("%s-%d.txt", name, next)
	}
}

// Write replaces what's in the file with the stacks of all goroutines, the most frequent
// one first. It needs no new file descriptor. Go keeps the innermost 32 calls of each.
func Write(file *os.File, now time.Time) error {
	records := make([]runtime.StackRecord, runtime.NumGoroutine())

	count, complete := runtime.GoroutineProfile(records)
	for !complete { // It started some more since.
		records = make([]runtime.StackRecord, count+count)
		count, complete = runtime.GoroutineProfile(records)
	}

	same := make(map[runtime.StackRecord]int)
	for _, record := range records[:count] {
		same[record]++
	}

	stacks := slices.SortedFunc(maps.Keys(same), func(a, b runtime.StackRecord) int {
		return same[b] - same[a]
	})

	text := fmt.Appendf(nil, "%d goroutines at %s\n", count, now.UTC().Format(time.RFC3339))

	for _, stack := range stacks {
		text = fmt.Appendf(text, "\n%d with this stack:\n", same[stack])

		var frame runtime.Frame

		frames := runtime.CallersFrames(stack.Stack())

		for more := true; more; {
			frame, more = frames.Next()
			text = fmt.Appendf(text, "%s %s:%d\n",
				frame.Function, path.Base(frame.File), frame.Line)
		}
	}

	truncated := file.Truncate(0)
	_, moved := file.Seek(0, io.SeekStart)
	_, written := file.Write(text)

	return errors.Join(truncated, moved, written)
}

// Folder has the dumps of a server.
type Folder string

// Newest returns the name of the dump that was written last, if that was after since, or "".
// The time in a dump's name is only when its server started.
func (f Folder) Newest(_ context.Context, since time.Time) string {
	for _, dump := range list(string(f)) {
		if dump.Size() > 0 && dump.ModTime().After(since) {
			return dump.Name()
		}
	}

	return ""
}

// list returns the dumps in the folder, the one that was written last first.
func list(folder string) []fs.FileInfo {
	var dumps []fs.FileInfo

	entries, _ := os.ReadDir(folder) // Without the folder, there's no dump.
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && info.Mode().IsRegular() && pattern.MatchString(info.Name()) {
			dumps = append(dumps, info)
		}
	}

	slices.SortStableFunc(dumps, func(a, b fs.FileInfo) int {
		return b.ModTime().Compare(a.ModTime())
	})

	return dumps
}
