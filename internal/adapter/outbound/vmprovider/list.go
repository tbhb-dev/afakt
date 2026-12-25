// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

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

	item.State, item.ExitCode, err = p.state(item.ID)
	if err != nil {
		return item, err
	}

	// A launch writes the record once. A workload removed meanwhile has none.
	info, err := os.Stat(filepath.Join(dir, "spec"))
	if err != nil {
		return item, errors.Join(err)
	}

	item.Image, _, _ = strings.Cut(record.Spec.ImageRef, "@")
	item.CreatedAt = info.ModTime().UTC().Truncate(time.Second)
	item.LLMProfile = savedProfile(record)

	return item, nil
}

func savedProfile(record boot) string {
	if record.Model == nil {
		return ""
	}

	return record.Model.Profile
}

// state puts a saved exit status before a missing supervisor, so a workload stays
// exited after both have ended. It reads the status last, because the supervisor
// can save it and end in between.
func (p Provider) state(workloadID string) (workload.LocalState, *int, error) {
	lost, err := p.Lost(workloadID)
	if err != nil {
		return workload.LocalLost, nil, err
	}

	status, ended, err := p.Exited(workloadID)

	switch {
	case ended:
		return workload.LocalExited, &status, nil
	case lost:
		return workload.LocalLost, nil, nil
	}

	return workload.LocalRunning, nil, err
}
