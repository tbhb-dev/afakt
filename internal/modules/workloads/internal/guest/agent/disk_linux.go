// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/pid1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/runtime"
)

const (
	cgroups   = "/sys/fs/cgroup"
	workDisk  = "/work"
	sealLimit = 2 * time.Second
)

// The errortype analyzer needs this to know how unix.Errno is used.
var _ error = unix.Errno(0)

// Seal stops the containers, syncs the disks and makes the work disk read-only.
// Nothing can write to it after that, so the host can be told that it's saved.
// Powering off under a running writer can leave zeros at the end of its file.
//
//coverage:ignore Needs root in a VM: it remounts the work disk.
func Seal(grace time.Duration, held runtime.Held) error {
	go unix.Sync() // Gets ahead while the containers end.

	err := runtime.StopContainers(cgroups, grace, held)
	if err != nil {
		return err
	}

	for deadline := time.Now().Add(sealLimit); ; time.Sleep(retryDelay) {
		unix.Sync()

		err := unix.Mount("", workDisk, "", unix.MS_REMOUNT|unix.MS_RDONLY, "")
		if err == nil {
			return nil
		}

		if !errors.Is(err, unix.EBUSY) || time.Now().After(deadline) {
			return fmt.Errorf("make %s read-only: %w", workDisk, err)
		}

		// Something outside the containers still writes. This spares PID 1 and this program.
		_ = unix.Kill(-1, unix.SIGKILL)
	}
}

// MountImage lays the scratch disk, which holds /var/lib, over the named disk and
// mounts the result at [runtime.Root]. The named disk stays as it is.
//
//coverage:ignore Needs root in a VM: it mounts the disks.
func MountImage(disk string) error {
	device, err := pid1.DeviceOf(disk)
	if err != nil {
		return err
	}

	base := filepath.Dir(runtime.Root)
	lower, upper, work := "/run/image", filepath.Join(base, "upper"), filepath.Join(base, "work")

	for _, folder := range []string{lower, upper, work, runtime.Root} {
		// The upper folder is the container's /, so every user can read it.
		err = os.MkdirAll(folder, 0o755) //nolint:gosec,mnd // As above.
		if err != nil {
			return fmt.Errorf("mount the image: %w", err)
		}
	}

	err = unix.Mount(device, lower, "erofs", unix.MS_RDONLY, "")
	if err != nil {
		return fmt.Errorf("mount the image disk: %w", err)
	}

	options := "lowerdir=" + lower + ",upperdir=" + upper + ",workdir=" + work

	err = unix.Mount("overlay", runtime.Root, "overlay", 0, options)
	if err != nil {
		return fmt.Errorf("mount over the image: %w", err)
	}

	return nil
}
