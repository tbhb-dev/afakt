// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files/host"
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
	view.Log = p.supervisorLog(dir)

	lost, err := p.Lost(workloadID)

	switch {
	case errors.Is(err, os.ErrNotExist), errors.Is(err, errManaged):
		return view, err
	case err != nil:
		damage(&view, ownerLock, err)
	default:
		p.viewExit(&view)

		if lost && view.ExitCode == nil {
			view.State = workload.LocalLost
		}
	}

	viewBoot(&view, dir)
	viewDisks(&view, dir)

	return view, nil
}

func damage(view *workload.LocalView, record string, reason error) {
	view.Damaged = append(view.Damaged, workload.Damage{Record: record, Reason: reason.Error()})
}

// viewExit fills the exit status, and the state of a held workload. Only a main
// process that ended leaves an exit record, so one that can't be read still
// means exited.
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
		view.LLMProfile = savedProfile(record)
		viewCommand(view, dir, record.Spec)
	}

	// The fetched reference has the digest, which the boot record may lack.
	ref = viewRef(view, dir, imageFile, ref)
	view.Image, view.ImageDigest, _ = strings.Cut(ref, "@")
	view.VMImage = viewRef(view, dir, vmImageFile, "")
}

// viewCommand fills the command of the main process: the person's words, or the
// image's own command. Until the image's disk is made, nobody knows the latter.
func viewCommand(view *workload.LocalView, dir string, spec workload.WorkloadSpec) {
	if !spec.ImageCommand {
		given := len(spec.Command) > 0
		view.HasCommand, view.Command = &given, spec.Command

		return
	}

	var image imagedisk.Image

	//nolint:gosec // The record lives in the private workload directory.
	data, err := os.ReadFile(filepath.Join(dir, imageSettings))
	if errors.Is(err, os.ErrNotExist) {
		return
	}

	if err == nil {
		err = json.Unmarshal(data, &image)
	}

	if err != nil {
		damage(view, imageSettings, err)

		return
	}

	command := image.Command(nil)
	if len(command) > 0 {
		view.HasCommand, view.Command = new(true), command
	}
}

// viewRef reads an image record from the workload folder. Without one, it
// returns fallback.
func viewRef(view *workload.LocalView, dir, name, fallback string) string {
	//nolint:gosec // The record lives in the private workload directory.
	data, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return fallback
	}

	if err == nil && len(data) == 0 {
		err = errEmpty
	}

	if err != nil {
		damage(view, name, err)

		return fallback
	}

	return string(data)
}

// viewDisks lists the disks that are in the workload folder.
func viewDisks(view *workload.LocalView, dir string) {
	view.Disks = []workload.LocalDisk{}

	for _, disk := range [][2]string{
		{baseDisk, filepath.Join(bootDir, baseDisk)},
		{scratchDisk, scratchDisk},
		{"workspace", workDisk},
	} {
		info, err := os.Stat(filepath.Join(dir, disk[1]))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			damage(view, disk[1], err)

			continue
		}

		used := host.New().Used(info)
		view.Disks = append(view.Disks,
			workload.LocalDisk{Name: disk[0], SizeBytes: info.Size(), UsedBytes: used})
	}
}
