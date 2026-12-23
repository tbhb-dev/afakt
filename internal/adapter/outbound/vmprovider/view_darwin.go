// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

var errEmpty = errors.New("it's empty")

// View describes one unmanaged workload and changes nothing. It returns
// [os.ErrNotExist] for an unknown ID. A record that it can't read is named in
// the result, which holds everything else.
func (p Provider) View(workloadID string) (workload.LocalView, error) {
	var view workload.LocalView

	dir := p.Folder(workloadID)

	_, err := os.Stat(dir)
	if err != nil {
		return view, errors.Join(err)
	}

	view.ID, view.Folder, view.State = workloadID, dir, workload.LocalUnknown

	lost, err := p.Lost(workloadID)

	switch {
	case errors.Is(err, os.ErrNotExist), errors.Is(err, errManaged):
		return view, err
	case err != nil:
		damage(&view, "owner", err)
	case lost:
		view.State = workload.LocalLost
	default:
		p.viewExit(&view)
	}

	viewBoot(&view, dir)
	viewDisks(&view, dir)

	return view, nil
}

func damage(view *workload.LocalView, record string, reason error) {
	view.Damaged = append(view.Damaged, workload.Damage{Record: record, Reason: reason.Error()})
}

// viewExit fills the state of a held workload. Only a main process that ended
// leaves an exit record, so one that can't be read still means exited.
func (p Provider) viewExit(view *workload.LocalView) {
	status, ended, err := p.Exited(view.ID)

	switch {
	case err != nil:
		view.State = workload.LocalExited

		damage(view, exitedRecord, err)
	case ended:
		view.State, view.ExitCode = workload.LocalExited, &status
	default:
		view.State = workload.LocalRunning
	}
}

// viewBoot fills what the boot record and the image records say.
func viewBoot(view *workload.LocalView, dir string) {
	info, err := os.Stat(filepath.Join(dir, "spec"))
	if err == nil {
		view.CreatedAt = info.ModTime().UTC().Truncate(time.Second)
	}

	var ref string

	record, err := readBoot(dir)
	if err != nil {
		damage(view, "spec", err)
	} else {
		ref = record.Spec.ImageRef
		given := len(record.Spec.Command) > 0
		view.HasCommand, view.Command = &given, record.Spec.Command
	}

	// The fetched reference has the digest, which the boot record may lack.
	ref = viewRef(view, dir, imageFile, ref)
	view.Image, view.ImageDigest, _ = strings.Cut(ref, "@")
	view.VMImage = viewRef(view, dir, vmImageFile, "")
}

// viewRef reads an image record from the workload folder, or else from its boot
// assets. Without either, it returns fallback.
func viewRef(view *workload.LocalView, dir, name, fallback string) string {
	for _, path := range []string{name, filepath.Join(bootDir, name)} {
		//nolint:gosec // The record lives in the private workload directory.
		data, err := os.ReadFile(filepath.Join(dir, path))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		ref := strings.TrimSpace(string(data))
		if err == nil && ref == "" {
			err = errEmpty
		}

		if err != nil {
			damage(view, path, err)

			return fallback
		}

		return ref
	}

	return fallback
}

// viewDisks lists the disks that are in the workload folder.
func viewDisks(view *workload.LocalView, dir string) {
	// The blocks of a file are counted in units of 512 bytes.
	const block = 512

	view.Disks = []workload.LocalDisk{}

	for _, disk := range [][2]string{
		{baseDisk, filepath.Join(bootDir, baseDisk)},
		{scratchDisk, scratchDisk},
		{workDisk, workDisk},
	} {
		info, err := os.Stat(filepath.Join(dir, disk[1]))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			damage(view, disk[1], err)

			continue
		}

		var used int64
		if stat, ok := info.Sys().(*syscall.Stat_t); ok {
			used = stat.Blocks * block
		}

		view.Disks = append(view.Disks,
			workload.LocalDisk{Name: disk[0], SizeBytes: info.Size(), UsedBytes: used})
	}
}
