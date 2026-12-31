// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// preparation is what a new workload has before it claims anything.
type preparation struct {
	boot  Boot
	disk  Disk
	image string // The reference of the workload's image.
}

// prepare does what a new workload with opts needs before anything belongs to it. It
// asks the server for models if the workload has a profile, finds the supervisor, makes
// the folders and disks that all workloads share, checks the free space, and names the
// image. It boots no virtual machine. Once ctx has ended, it returns an error.
func (s Service) prepare(ctx context.Context, opts workload.LocalOptions) (preparation, error) {
	var ready preparation

	boot, link, err := s.Host.Open(ctx)
	if err != nil {
		return ready, errors.Join(err)
	}

	if opts.LLMProfile != "" {
		err = s.ModelSocket.Check(ctx, link)
		if err != nil {
			return ready, errors.Join(err)
		}
	}

	disk, err := boot.Prepare(ctx)
	if err != nil {
		return ready, errors.Join(err)
	}

	err = s.checkDisk(disk.Folder)
	if err != nil {
		return ready, err
	}

	image, err := boot.Resolve(ctx, opts.Image)
	if err != nil {
		return ready, errors.Join(err)
	}

	ready.boot, ready.disk, ready.image = boot, disk, image

	return ready, errors.Join(context.Cause(ctx))
}
