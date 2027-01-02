// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite_test

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
)

// Either path can be moved, replaced, or restored independently.
func TestWatchFilesFollowIdentity(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		database, lock := databaseFiles(t, t.TempDir())
		watch, err := sqlite.WatchFiles(t.Context(), slog.New(slog.DiscardHandler), database, lock)
		mustWatch(t, err)

		defer watch.Stop()

		type state int

		const (
			original state = iota
			missing
			replaced
		)

		files := [2]string{database, lock}
		states := [2]state{original, original}

		for _, next := range rapid.SliceOfN(rapid.IntRange(0, 5), 1, 16).Draw(trial, "changes") {
			file, target := next/3, state(next%3)
			path := files[file]

			switch states[file] {
			case original:
				mustWatch(t, os.Rename(path, path+".saved"))
			case replaced:
				mustWatch(t, os.Remove(path))
			case missing:
			}

			switch target {
			case original:
				mustWatch(t, os.Rename(path+".saved", path))
			case replaced:
				mustWatch(t, os.WriteFile(path, nil, 0o600))
			case missing:
			}

			states[file] = target

			want := states == [2]state{original, original}
			if got := watch.Present(t.Context()); got != want {
				trial.Fatalf("files in states %v: present = %v, want %v", states, got, want)
			}
		}
	})
}

func TestWatchFilesLogsWhileIdle(t *testing.T) {
	t.Parallel()

	database, lock := databaseFiles(t, t.TempDir())

	synctest.Test(t, func(t *testing.T) {
		var log bytes.Buffer

		logger := slog.New(slog.NewTextHandler(&log, nil))
		watch, err := sqlite.WatchFiles(t.Context(), logger, database, lock)
		mustWatch(t, err)

		defer watch.Stop()

		mustWatch(t, os.Rename(lock, lock+".saved"))
		time.Sleep(15 * time.Second)
		synctest.Wait()

		const report = "fault=server-folder-deleted subject=server.db.lock state="
		if strings.Count(log.String(), report+"unresolved") != 1 {
			t.Fatalf("want one report within 15 seconds, got %s", log.String())
		}

		mustWatch(t, os.Rename(lock+".saved", lock))
		time.Sleep(15 * time.Second)
		synctest.Wait()

		if strings.Count(log.String(), report+"ended") != 1 {
			t.Fatalf("want one recovery report, got %s", log.String())
		}
	})
}

func TestWatchFilesRequiresBothPaths(t *testing.T) {
	t.Parallel()

	database, lock := databaseFiles(t, t.TempDir())
	mustWatch(t, os.Remove(lock))

	_, err := sqlite.WatchFiles(t.Context(), slog.New(slog.DiscardHandler), database, lock)
	if !errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), filepath.Dir(lock)) {
		t.Fatalf("want missing file error without the path, got %v", err)
	}
}

func databaseFiles(t *testing.T, folder string) (string, string) {
	t.Helper()

	db := filepath.Join(folder, "server.db")
	lock := db + ".lock"
	mustWatch(t, os.WriteFile(db, nil, 0o600))
	mustWatch(t, os.WriteFile(lock, nil, 0o600))

	return db, lock
}

func mustWatch(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
