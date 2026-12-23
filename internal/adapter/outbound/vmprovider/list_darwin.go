// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

var (
	errNoRecord = errors.New("it has no boot record")
	errMisfiled = errors.New("its boot record names a workload that belongs in another folder")
)

// List describes the unmanaged workloads, newest first, and changes nothing. It
// also returns the folders that don't say which workload they belong to.
func (p Provider) List() ([]workload.Local, []Stranded, error) {
	entries, err := os.ReadDir(p.State)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, errors.Join(err)
	}

	var found []workload.Local

	var skipped []Stranded

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		dir := filepath.Join(p.State, entry.Name())
		item, err := p.describe(dir)

		switch {
		case err == nil:
			found = append(found, item)
		case !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errManaged):
			skipped = append(skipped, Stranded{Dir: dir, Reason: err, Dead: false})
		}
	}

	slices.SortFunc(found, func(a, b workload.Local) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), strings.Compare(a.ID, b.ID))
	})

	return found, skipped, nil
}

// describe returns [os.ErrNotExist] for a folder that's being made or removed.
func (p Provider) describe(dir string) (workload.Local, error) {
	var item workload.Local

	record, err := readBoot(dir)
	if errors.Is(err, os.ErrNotExist) {
		info, statErr := os.Stat(dir)
		if statErr != nil || time.Since(info.ModTime()) < recordGrace {
			return item, os.ErrNotExist
		}

		return item, errNoRecord
	}

	if err != nil {
		return item, err
	}

	item.ID = record.Spec.Labels[idLabel]

	switch {
	case record.Managed:
		return item, errManaged
	case p.Folder(item.ID) != dir:
		return item, errMisfiled
	}

	lost, err := p.Lost(item.ID)
	if err != nil {
		return item, err
	}

	// A launch writes the record once. A workload removed meanwhile has none.
	info, err := os.Stat(filepath.Join(dir, "spec"))
	if err != nil {
		return item, errors.Join(err)
	}

	// Lost wins, even when the main process had ended before.
	item.State = workload.LocalLost
	if !lost {
		item.State, item.ExitCode, err = p.held(item.ID)
		if err != nil {
			return item, err
		}
	}

	item.Image, _, _ = strings.Cut(record.Spec.ImageRef, "@")
	item.CreatedAt = info.ModTime().UTC().Truncate(time.Second)

	return item, nil
}

// held returns the state of a workload that still has its supervisor.
func (p Provider) held(workloadID string) (workload.LocalState, *int, error) {
	status, ended, err := p.Exited(workloadID)
	if ended {
		return workload.LocalExited, &status, nil
	}

	return workload.LocalRunning, nil, err
}
