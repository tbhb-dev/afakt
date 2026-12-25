// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const lostLine = "level=ERROR msg=fault fault=server-folder-deleted subject="

// place is what can be at the path of one of the server's files.
type place struct {
	name, line string // The line is the log's for a change to this place.
	make       func() error
}

// places returns what can be at run/server.db in root. The first is the server's own
// file. The files that links lead to are outside run, so each place starts without it.
func places(root string) []place {
	folder, own, other := filepath.Join(root, "run"), filepath.Join(root, "own"), root
	path := filepath.Join(folder, "server.db")
	ended := "level=INFO msg=fault fault=server-folder-deleted subject=server.db state=ended"
	lost := lostLine + "server.db state=unresolved"
	unknown := `level=ERROR msg="server not ready" file=server.db error="can't check this file: `

	return []place{
		{"own file", ended, func() error { return os.Symlink(own, path) }},
		{"nothing", lost, func() error { return nil }},
		{"new file", lost, func() error { return os.WriteFile(path, nil, 0o600) }},
		{"link elsewhere", lost, func() error { return os.Symlink(other, path) }},
		{"file as the folder", unknown, func() error {
			return errors.Join(os.Remove(folder), os.WriteFile(folder, nil, 0o600))
		}},
	}
}

// Whatever happened to a path before, each look says whether it leads to the server's own
// file now. However many looks there are at once, the log has each change once.
func TestOwnFilesFollowPath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	folder, all := filepath.Join(root, "run"), places(root)
	requireOK(t, os.WriteFile(filepath.Join(root, "own"), nil, 0o600))

	put := func(at place) {
		requireOK(t, os.RemoveAll(folder))
		requireOK(t, errors.Join(os.Mkdir(folder, 0o700), at.make()))
	}

	rapid.Check(t, func(run *rapid.T) {
		var logs bytes.Buffer

		files, before := newOwnFiles(slog.New(slog.NewTextHandler(&logs, nil))), all[0]
		put(before)
		requireOK(t, files.add(databaseCheck, filepath.Join(folder, "server.db")))

		for _, index := range rapid.SliceOfN(rapid.IntRange(0, 4), 1, 8).Draw(run, "places") {
			now := all[index]
			put(now)
			logs.Reset()

			answers := make([]bool, rapid.IntRange(1, 4).Draw(run, "looks"))

			var looks sync.WaitGroup
			for look := range answers {
				looks.Go(func() { answers[look] = files.present(t.Context(), databaseCheck) })
			}

			looks.Wait()

			lines, text := map[bool]int{true: 1}[now.line != before.line], logs.String()

			if slices.Contains(answers, index != 0) || strings.Count(text, now.line) != lines ||
				strings.Count(text, "\n") != lines || strings.Contains(text, root) ||
				strings.Contains(text, "since=0001") {
				run.Fatalf("%s: answers %t, want %d lines: %s", now.name, answers, lines, text)
			}

			before = now
		}
	})
}

// Without any request, the log names every lost file in time. What the server deletes
// after its end is no loss, even if a request still looks.
func TestWatchLogsLostFile(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		lost := time.Duration(rapid.Int64Range(0, int64(3*lockCheckInterval)).Draw(run, "lost"))
		endsFirst := rapid.Bool().Draw(run, "ends first")
		folder := filepath.Join(t.TempDir(), "run")
		database, socket := filepath.Join(folder, "server.db"), filepath.Join(folder, "server.sock")
		model := filepath.Join(folder, "link.sock")

		var logs bytes.Buffer

		files := newOwnFiles(slog.New(slog.NewTextHandler(&logs, nil)))

		requireOK(t, os.Mkdir(folder, 0o700))
		requireOK(t, os.WriteFile(database, nil, 0o600))
		requireOK(t, os.WriteFile(socket, nil, 0o600))
		requireOK(t, os.WriteFile(model, nil, 0o600))
		requireOK(t, files.add(databaseCheck, database))
		requireOK(t, files.add(socketCheck, socket))
		requireOK(t, files.add(modelCheck, model))

		synctest.Test(t, func(t *testing.T) {
			ctx, end := context.WithCancel(t.Context())
			defer end()

			go files.watch(ctx, lockCheckInterval)

			time.Sleep(lost)

			if endsFirst {
				end()
			}

			requireOK(t, os.RemoveAll(folder))
			time.Sleep(lockCheckInterval)
			synctest.Wait()

			if endsFirst && files.present(ctx) {
				t.Error("a server that ended has its files")
			}
		})

		text, want := logs.String(), map[bool]int{true: 0, false: 1}[endsFirst]
		modelLost := "level=ERROR msg=fault fault=model-socket-missing subject=link.sock " +
			"state=unresolved"

		for part, count := range map[string]int{
			lostLine + "server.db ": want, lostLine + "server.sock ": want,
			modelLost: want, "source=model_socket": want,
			errFileGone.Error(): 3 * want, "\n": 3 * want,
		} {
			if strings.Count(text, part) != count {
				run.Errorf("want %d lines with %q: %s", count, part, text)
			}
		}
	})
}

// A server that can't take a lock still checks its database.
func TestDatabaseFilesWithoutLock(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = stateFolder(t)

	store, err := openStore(t.Context(), cfg.Folders.Store)
	requireOK(t, err)

	defer func() { requireOK(t, store.Close()) }()

	held, err := sqlite.LockServer(filepath.Join(cfg.Folders.Store, "server.db"))
	requireOK(t, err)

	defer func() { requireOK(t, held.Release()) }()

	for count, lock := range map[int]port.ServerLock{1: noLock{memoryLock{}}, 2: held} {
		files, err := databaseFiles(nil, cfg, lock)
		if err != nil || len(files.files) != count || !files.present(t.Context(), databaseCheck) {
			t.Errorf("want %d healthy files: %v", count, err)
		}
	}
}
