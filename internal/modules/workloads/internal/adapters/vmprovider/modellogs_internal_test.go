// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// A supervisor gets the person's home, and nothing else that could hold a credential.
func TestSupervisorEnvironment(t *testing.T) {
	dir := t.TempDir()

	t.Setenv("GITHUB_TOKEN", "registry-secret")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://person:made-up-password@127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "authorization=made-up-token")
	t.Setenv("HOME", dir)

	env := supervisorEnv()

	all := strings.Join(env, "\n")
	if !slices.Contains(env, "HOME="+dir) || strings.Contains(all, "registry-secret") ||
		strings.Contains(all, "OTEL_") {
		t.Fatalf("supervisor environment: %v", env)
	}
}

// Safety: whatever happens between two cleanups, a cleanup removes only logs of
// deleted workloads, the oldest first, and no more than the limit asks for. Liveness:
// when it returns, those logs count at most the limit.

func TestOldModelLogs(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		var logs modelLogs

		logs.folder, logs.state = t.TempDir(), t.TempDir()
		logs.limit = blockSize * rapid.Int64Range(0, 6).Draw(draw, "limit in blocks")

		for range rapid.IntRange(3, 8).Draw(draw, "deleted workloads") {
			logs.create(draw)
			logs.write(draw)
			logs.remove(draw)
		}

		draw.Repeat(map[string]func(*rapid.T){
			"create": logs.create, "write": logs.write, "delete": logs.remove, "clean": logs.clean,
		})
	})
}

// modelLogs is a log folder and a state folder.
type modelLogs struct {
	folder, state string
	limit         int64
	ids, seconds  int
}

func (l *modelLogs) create(draw *rapid.T) {
	l.ids++
	name := filepath.Base(new(Provider).Folder(strconv.Itoa(l.ids)))
	noError(draw, os.Mkdir(filepath.Join(l.state, name), privateDir))
}

// pick draws the folder name of a workload that exists.
func (l *modelLogs) pick(draw *rapid.T) string {
	names := namesIn(l.state)
	if len(names) == 0 {
		draw.Skip("no workload")
	}

	return rapid.SampledFrom(names).Draw(draw, "workload")
}

func (l *modelLogs) write(draw *rapid.T) {
	path := filepath.Join(l.folder, l.pick(draw)+modelLogEnd)
	l.seconds += rapid.IntRange(0, 1).Draw(draw, "seconds later")
	size := blockSize * rapid.Int64Range(0, 3).Draw(draw, "blocks")
	noError(draw, sparse(path, size, time.Unix(int64(l.seconds), 0)))
}

func (l *modelLogs) remove(draw *rapid.T) {
	noError(draw, os.Remove(filepath.Join(l.state, l.pick(draw))))
}

// onDisk returns the logs of existing workloads, and those of deleted ones, oldest
// first. Logs of the same time stay in the order of their names.
func (l *modelLogs) onDisk(draw *rapid.T) ([]string, []os.FileInfo) {
	exist, deleted := []string{}, []os.FileInfo{}

	for _, name := range namesIn(l.folder) {
		info, err := os.Stat(filepath.Join(l.folder, name))
		if err != nil {
			draw.Fatal(err)

			continue // For the nil analyzer.
		}

		_, err = os.Stat(filepath.Join(l.state, strings.TrimSuffix(name, modelLogEnd)))
		if err == nil {
			exist = append(exist, name)
		} else {
			deleted = append(deleted, info)
		}
	}

	slices.SortStableFunc(deleted, func(a, b os.FileInfo) int {
		return a.ModTime().Compare(b.ModTime())
	})

	return exist, deleted
}

func (l *modelLogs) clean(draw *rapid.T) {
	exist, deleted := l.onDisk(draw)
	folder, folderErr := os.OpenRoot(l.folder)
	workloads, stateErr := os.OpenRoot(l.state)
	noError(draw, folderErr, stateErr)

	defer func() { _, _ = folder.Close(), workloads.Close() }()

	old, err := oldModelLogs(folder, workloads, l.limit)
	noError(draw, err)

	if len(old) > len(deleted) || !slices.Equal(infoNames(old), infoNames(deleted[:len(old)])) {
		draw.Fatalf("chose %v of %v", infoNames(old), infoNames(deleted))
	}

	var kept int64
	for _, info := range deleted[len(old):] {
		kept += max(info.Size(), blockSize)
	}

	if kept > l.limit ||
		len(old) > 0 && kept+max(deleted[len(old)-1].Size(), blockSize) <= l.limit {
		draw.Fatalf("%d bytes stay with a limit of %d", kept, l.limit)
	}

	noError(draw, cleanModelLogs(l.folder, l.state, l.limit))

	want := slices.Sorted(slices.Values(append(exist, infoNames(deleted[len(old):])...)))
	if got := namesIn(l.folder); !slices.Equal(got, want) {
		draw.Fatalf("got %v, want %v", got, want)
	}
}

// Safety: a cleanup removes nothing but the logs of connections, and without the state
// folder, it removes none of them.
func TestCleanModelLogsLeavesOthers(t *testing.T) {
	t.Parallel()

	logs, state := t.TempDir(), t.TempDir()
	name := func(id string) string { return filepath.Base(new(Provider).Folder(id)) }
	err := errors.Join(
		os.Symlink("target", filepath.Join(logs, name("link")+modelLogEnd)),
		os.Mkdir(filepath.Join(logs, name("folder")+modelLogEnd), privateDir),
	)

	for _, file := range []string{
		"target", "worker.out.log", name("failed") + failedEnd, name("own") + ".log", "ID.model.log",
	} {
		err = errors.Join(err, os.WriteFile(filepath.Join(logs, file), nil, privateFile))
	}

	want, gone := namesIn(logs), name("gone")+modelLogEnd

	err = errors.Join(err, os.WriteFile(filepath.Join(logs, gone), nil, privateFile))
	if err != nil {
		t.Fatal(err)
	}

	err = cleanModelLogs(logs, filepath.Join(state, "missing"), 0)
	if !errors.Is(err, os.ErrNotExist) || !slices.Contains(namesIn(logs), gone) {
		t.Fatalf("without the state folder: %v, %v", err, namesIn(logs))
	}

	err = cleanModelLogs(logs, state, 0)
	if err != nil || !slices.Equal(namesIn(logs), want) {
		t.Fatalf("got %v, want %v: %v", namesIn(logs), want, err)
	}
}

// Safety: a failed lookup leaves the logs in place and reports why.
func TestCleanModelLogsCannotCheckWorkload(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root can search the state folder")
	}

	logs, state := t.TempDir(), t.TempDir()

	var provider Provider

	provider.Logs, provider.State = logs, state
	log := provider.modelLog(provider.Folder("gone"))
	err := errors.Join(
		os.WriteFile(log, nil, privateFile),
		os.Chmod(state, 0o400),
	)

	//nolint:gosec // Restore the private folder after the test.
	t.Cleanup(func() { _ = os.Chmod(state, privateDir) })

	if err != nil {
		t.Fatal(err)
	}

	err = cleanModelLogs(logs, state, 0)
	_, statErr := os.Stat(log)

	if !errors.Is(err, os.ErrPermission) || statErr != nil {
		t.Fatalf("cleanup: %v, log: %v", err, statErr)
	}
}

// Safety: a workload that starts while cleanups run keeps its log. A log that another
// cleanup removed first is no error.
func TestCleanModelLogsBesideOthers(t *testing.T) {
	t.Parallel()

	logs, state := t.TempDir(), t.TempDir()
	ended := make(chan error, 2)

	var launched atomic.Bool

	for range cap(ended) {
		go func() {
			var err error
			for err == nil && !launched.Load() {
				err = cleanModelLogs(logs, state, 0)
			}

			ended <- err
		}()
	}

	var err error

	// Each workload starts as a launch does, folder first. Every second one is deleted.
	for number := range 400 {
		name := filepath.Base(new(Provider).Folder(strconv.Itoa(number)))
		folder := filepath.Join(state, name)
		err = errors.Join(err, os.Mkdir(folder, privateDir),
			os.WriteFile(filepath.Join(logs, name+modelLogEnd), nil, privateFile))

		if number%2 == 0 {
			err = errors.Join(err, os.Remove(folder))
		}
	}

	launched.Store(true)

	err = errors.Join(err, <-ended, <-ended, cleanModelLogs(logs, state, 0))
	if err != nil || len(namesIn(logs)) != 200 {
		t.Fatalf("%d logs stayed, want 200: %v", len(namesIn(logs)), err)
	}
}

// sparse makes a file of this size, last written at this time, without any content.
func sparse(path string, size int64, at time.Time) error {
	return errors.Join(os.WriteFile(path, nil, privateFile),
		os.Truncate(path, size), os.Chtimes(path, at, at))
}

// namesIn lists a folder, sorted. A folder that can't be read is empty.
func namesIn(dir string) []string {
	entries, _ := os.ReadDir(dir)
	names := make([]string, len(entries))

	for index, entry := range entries {
		names[index] = entry.Name()
	}

	return names
}

func infoNames(infos []os.FileInfo) []string {
	names := make([]string, len(infos))
	for index, info := range infos {
		names[index] = info.Name()
	}

	return names
}

func noError(draw *rapid.T, errs ...error) {
	err := errors.Join(errs...)
	if err != nil {
		draw.Fatal(err)
	}
}
