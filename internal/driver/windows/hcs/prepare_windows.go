// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const copyChunk = 1 << 20 // Between two looks at ctx.

// makeDisks gives the VM a file of its own for each disk, dir/NAME.vhd, and
// returns the disks with those paths. It copies a read-only disk, because
// workloads can share it, and links a writable one, which is this VM's own. A
// failed or canceled call leaves none of the files.
func makeDisks(
	ctx context.Context, dir string, disks []workload.Disk,
) (_ []workload.Disk, failure error) {
	made := make([]workload.Disk, 0, len(disks))

	defer func() {
		if failure != nil {
			failure = errors.Join(failure, removeDisks(made))
		}
	}()

	for _, disk := range disks {
		source := disk.Path
		disk.Path = filepath.Join(dir, disk.Name+".vhd")

		var err error
		if disk.ReadOnly {
			err = copyDisk(ctx, source, disk.Path)
		} else {
			err = os.Link(source, disk.Path) // Dir has to be on the disk's volume.
		}

		if err == nil {
			made = append(made, disk)
			err = errors.Join(addFooter(disk.Path), ctx.Err())
		}

		if err != nil {
			return nil, fmt.Errorf("prepare disk %s: %w", disk.Name, err)
		}
	}

	return made, nil
}

// copyDisk copies the file at source to the new file dest until ctx ends. It
// never replaces a file, and a failed call leaves none.
func copyDisk(ctx context.Context, source, dest string) (failure error) {
	from, err := os.Open(filepath.Clean(source))
	if err != nil {
		return fmt.Errorf("copy a disk: %w", err)
	}

	defer func() { _ = from.Close() }()

	target, err := os.OpenFile(filepath.Clean(dest), os.O_CREATE|os.O_EXCL|os.O_WRONLY, privateFile)
	if err != nil {
		return fmt.Errorf("copy a disk: %w", err)
	}

	defer func() {
		failure = errors.Join(failure, target.Close())
		if failure != nil {
			failure = errors.Join(failure, os.Remove(dest))
		}
	}()

	for err == nil {
		err = ctx.Err()
		if err == nil {
			_, err = io.CopyN(target, from, copyChunk)
		}
	}

	if errors.Is(err, io.EOF) {
		return nil
	}

	return fmt.Errorf("copy %s: %w", source, err)
}

// removeDisks removes the files that makeDisks made.
func removeDisks(disks []workload.Disk) error {
	failed := make([]error, 0, len(disks))
	for _, disk := range disks {
		failed = append(failed, os.Remove(disk.Path))
	}

	return errors.Join(failed...)
}
