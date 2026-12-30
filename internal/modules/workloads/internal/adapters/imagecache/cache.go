// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package imagecache keeps the cache of downloads and image disks under a size limit. A file's
// modification time says when a workload last used it, so whoever reuses one sets that time.
package imagecache

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const (
	// Limit is the most bytes that the cache keeps.
	Limit = 50_000_000_000

	// UsesFile is the record in a workload's folder that names what it uses of the cache,
	// one path on each line.
	UsesFile = "cache-uses"

	lockFile = "lock"
	// workloadFolders holds the absolute path of each workload folder that recorded its uses.
	workloadFolders = "workload-folders"

	private = 0o600
)

var _ error = syscall.Errno(0) // The errortype analyzer needs it.

// Use keeps [Clean] away from the cache in dir until the lock ends. Hold it while fetching, and
// until [Record] has named what the workload uses. It waits for a running cleanup until ctx ends.
func Use(ctx context.Context, dir string) (*files.Lock, error) {
	name := filepath.Join(dir, lockFile)

	err := errors.Join(
		os.MkdirAll(filepath.Join(dir, workloadFolders), 0o700), //nolint:mnd // Private.
		atomicfile.Create(name),
	)
	if err != nil {
		return nil, fmt.Errorf("prepare the image cache: %w", err)
	}

	held, err := files.WaitLock(ctx, name, files.Shared)
	if err != nil {
		return nil, fmt.Errorf("lock the image cache: %w", err)
	}

	return held, nil
}

// Cache is the image cache for a caller that needs no lock of a system.
type Cache struct{}

// Use is [Use]. Its error has no path, because a person can get it.
func (Cache) Use(ctx context.Context, dir string) (func(), error) {
	held, err := Use(ctx, dir)
	if err == nil {
		return func() { _ = held.Unlock() }, nil
	}

	return nil, failed(err)
}

// Clean is [Clean] down to [Limit]. Its error has no path, because it goes into a log.
func (Cache) Clean(dir string) error {
	err := Clean(dir, Limit)
	if err != nil {
		return failed(err)
	}

	return nil
}

// failed says in fixed words why the cache didn't work.
func failed(err error) *workloads.ImageError {
	reason := "the cache can't be used"
	if errors.Is(err, syscall.ENOSPC) {
		reason = "the disk is full"
	}

	return &workloads.ImageError{Kind: workloads.ErrImagePull, Reason: reason}
}

// Record says that the workload in folder uses the files at these slash-separated paths in the
// cache in dir. They stay while the folder says so.
func Record(dir, folder string, uses []string) error {
	folder, err := filepath.Abs(folder)
	if err != nil {
		return errors.Join(err)
	}

	err = os.WriteFile(filepath.Join(folder, UsesFile), []byte(strings.Join(uses, "\n")), private)
	if err != nil {
		return errors.Join(err)
	}

	sum := sha256.Sum256([]byte(folder))

	return errors.Join(os.WriteFile(filepath.Join(dir, workloadFolders, hex.EncodeToString(sum[:])),
		[]byte(folder), private))
}

type entry struct {
	name string // Slash-separated, in the cache.
	info fs.FileInfo
}

// Clean removes partial downloads, and then the files that nobody used for the longest time until
// the cache has at most limit bytes. What a workload uses stays. It does nothing while anyone holds
// [Use]. Under the limit it reads only the workload folder records.
func Clean(dir string, limit int64) error {
	held, err := files.TryLock(filepath.Join(dir, lockFile), files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		return nil
	}

	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = held.Unlock() }()

	err = errors.Join(removePartials(filepath.Join(dir, "partial")), forget(dir))
	if err != nil {
		return err
	}

	found, total, err := entries(dir)
	if err != nil {
		return err
	}

	if total <= limit {
		return nil
	}

	return remove(dir, found, total-limit)
}

// remove removes the oldest of found that no workload uses, until excess bytes are gone.
func remove(dir string, found []entry, excess int64) error {
	kept, err := used(dir)
	if err != nil {
		return err
	}

	slices.SortFunc(found, func(a, b entry) int {
		return cmp.Or(a.info.ModTime().Compare(b.info.ModTime()), cmp.Compare(a.name, b.name))
	})

	for _, old := range found {
		if excess <= 0 {
			break
		}

		if !kept[old.name] {
			removeErr := os.Remove(filepath.Join(dir, filepath.FromSlash(old.name)))
			if removeErr == nil {
				excess -= old.info.Size()
			}

			err = errors.Join(err, removeErr)
		}
	}

	return err
}

// entries lists what can go, with the size of all of it.
func entries(dir string) ([]entry, int64, error) {
	var (
		found []entry
		total int64
	)

	for _, folder := range []string{"blobs", "images"} {
		list, err := os.ReadDir(filepath.Join(dir, folder))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, 0, errors.Join(err)
		}

		for _, file := range list {
			info, err := file.Info()
			if err != nil {
				return nil, 0, errors.Join(err)
			}

			found = append(found, entry{path.Join(folder, file.Name()), info})
			total += info.Size()
		}
	}

	return found, total, nil
}

// removePartials removes unfinished downloads and their lock files while Clean
// holds the cache's exclusive lock. Every writer holds Use while downloading.
func removePartials(folder string) error {
	list, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	for _, file := range list {
		err = errors.Join(err, os.Remove(filepath.Join(folder, file.Name())))
	}

	return errors.Join(err)
}

// forget drops records for workload folders that are gone.
func forget(dir string) error {
	list, err := os.ReadDir(filepath.Join(dir, workloadFolders))
	for _, record := range list {
		name := filepath.Join(dir, workloadFolders, record.Name())

		folder, readErr := readFolder(name)
		if readErr == nil {
			_, readErr = os.Stat(folder)
			if errors.Is(readErr, fs.ErrNotExist) {
				readErr = os.Remove(name)
			}
		}

		err = errors.Join(err, readErr)
	}

	return errors.Join(err)
}

// used is what the workloads use.
func used(dir string) (map[string]bool, error) {
	list, err := os.ReadDir(filepath.Join(dir, workloadFolders))
	if err != nil {
		return nil, errors.Join(err)
	}

	kept := make(map[string]bool)

	for _, record := range list {
		folder, err := readFolder(filepath.Join(dir, workloadFolders, record.Name()))
		if err != nil {
			return nil, err
		}

		held, err := holds(folder)

		var data []byte

		if err == nil && held {
			//nolint:gosec // A record in the workload's private folder.
			data, err = os.ReadFile(filepath.Join(folder, UsesFile))
		}

		// Its folder can go at any time.
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, errors.Join(err)
		}

		for name := range strings.SplitSeq(string(data), "\n") {
			kept[name] = true
		}
	}

	return kept, nil
}

func readFolder(name string) (string, error) {
	data, err := os.ReadFile(filepath.Clean(name))

	return string(data), errors.Join(err)
}

// holds reports whether the workload in folder still needs what it uses. It does while its
// supervisor holds the lock on its owner file. A workload without one is lost, and can only
// be deleted.
func holds(folder string) (bool, error) {
	held, err := files.TryLock(filepath.Join(folder, "owner"), files.Shared)
	if errors.Is(err, files.ErrLocked) {
		return true, nil
	}

	if err != nil {
		return false, errors.Join(err)
	}

	return false, errors.Join(held.Unlock())
}
