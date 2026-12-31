// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagecache"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
)

// taker records what a workload uses of the cache: the VM image that the folder assets
// names, and the image's disk.
type taker func(assets string, image imagedisk.Image) error

// prepare gets the images that a workload with plan needs. It puts what a boot reads into
// the folder dir, checks each part by its digest, takes the private image through the
// server or from the cache, and makes the image's disk in the cache.
//
// It starts no virtual machine and claims nothing: no folder of a workload, no slot of a
// worker, and a share of the cache's lock only while it runs. The end of ctx stops it,
// also during a download, and a later call goes on from the parts that are whole. A
// failure is a [workloads.ErrImage], unless ctx has ended: then a worker stopped or
// somebody canceled.
//
// take runs before the cache's lock is free, so that no cleanup comes between. A
// preparation without a workload has nothing to record, and gives nil.
func (plan boot) prepare(ctx context.Context, dir string, from source, take taker) error {
	if plan.Cache != "" {
		held, err := imagecache.Use(ctx, plan.Cache)
		if err != nil {
			return fmt.Errorf("image cache: %w", err)
		}
		defer func() { _ = held.Unlock() }()
	}

	err := prepareAssets(ctx, dir, plan, from)
	if err == nil {
		// Report an incomplete folder or an unfit image here, before a VM boots.
		var (
			assets string
			image  imagedisk.Image
		)

		assets, image, err = plan.imageDisk(ctx, dir)
		if err == nil && take != nil {
			err = take(assets, image)
		}
	}

	if err != nil && ctx.Err() == nil {
		return imageError{err}
	}

	return errors.Join(err)
}

// imageError reads as its cause, and is a [workloads.ErrImage] too.
type imageError struct{ error }

func (e imageError) Unwrap() []error { return []error{e.error, workloads.ErrImage} }
