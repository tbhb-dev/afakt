// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/opencontainers/go-digest"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// provision readies dir for a new supervisor. The caller holds the owner lock.
func provision(ctx context.Context, dir string, plan boot, from source) error {
	// A caller that died while fetching leaves its partial folder behind.
	partial, err := filepath.Glob(filepath.Join(dir, bootDir+"-*"))
	if err != nil {
		return errors.Join(err)
	}

	for _, path := range partial {
		err = os.RemoveAll(path)
		if err != nil {
			return errors.Join(err)
		}
	}

	err = plan.fillCache(ctx, dir, from)
	if err != nil {
		return err
	}

	// The new workload has its disks, so a failure here is only worth a warning.
	if plan.Cache != "" {
		err = imagecache.Clean(plan.Cache, imagecache.Limit)
		if err != nil {
			slog.WarnContext(ctx, "image cache not cleaned", "folder", plan.Cache, "reason", err)
		}
	}

	return keepRefs(dir)
}

// fillCache fetches the images and makes the image's disk. No cleanup runs until
// the workload's folder says what it uses.
func (plan boot) fillCache(ctx context.Context, dir string, from source) error {
	if plan.Cache != "" {
		held, err := imagecache.Use(plan.Cache)
		if err != nil {
			return fmt.Errorf("image cache: %w", err)
		}
		defer func() { _ = held.Unlock() }()
	}

	err := prepareAssets(ctx, dir, plan, from)
	if err != nil {
		return err
	}

	// Report an incomplete folder or an unfit image here: a local supervisor's
	// log doesn't last.
	return plan.makeImage(ctx, dir)
}

// makeImage makes the disk of the workload's image, unless the cache has it, and
// records it in the workload directory dir. A reference with a digest takes that
// manifest from the image's layout.
func (plan boot) makeImage(ctx context.Context, dir string) error {
	ready, err := plan.finished(dir)
	if err != nil {
		return err
	}

	folder, err := filepath.Abs(filepath.Join(cmp.Or(plan.Cache, dir), "images"))
	if err != nil {
		return errors.Join(err)
	}

	cache, err := imagedisk.Open(folder)
	if err != nil {
		return fmt.Errorf("image disks: %w", err)
	}

	_, sum, _ := strings.Cut(ready.Spec.ImageRef, "@")

	image, err := cache.Image(
		ctx, filepath.Join(ready.Assets, "oci"), runtime.GOARCH, digest.Digest(sum),
	)
	if err == nil {
		err = checkImageConfig(image)
	}

	if err != nil {
		return fmt.Errorf("image %s: %w", ready.Spec.ImageRef, err)
	}

	data, err := json.Marshal(image)
	if err == nil && plan.Cache != "" {
		err = plan.recordUses(dir, ready.Assets, image.Disk)
	}

	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(os.WriteFile(filepath.Join(dir, imageSettings), data, privateFile))
}

// checkImageConfig refuses image settings that the current guest can't apply,
// so none is ignored silently.
func checkImageConfig(image imagedisk.Image) error {
	if len(image.Entrypoint) > 0 {
		return fmt.Errorf(
			"ENTRYPOINT isn't supported yet; use an image without ENTRYPOINT or omit --image: %w",
			workload.ErrUnsupported,
		)
	}

	if image.User != "" && image.User != "1000" && image.User != "1000:1000" {
		return fmt.Errorf(
			"USER %q isn't supported yet; use an image with no USER, 1000, or 1000:1000, or omit --image: %w",
			image.User,
			workload.ErrUnsupported,
		)
	}

	return nil
}

// recordUses says what the workload in dir uses of the cache: the VM image that
// fetching named in the folder assets, and the image's disk.
func (plan boot) recordUses(dir, assets, disk string) error {
	// An offline fixture fetched no VM image.
	//nolint:gosec // A record in the private workload directory.
	data, err := os.ReadFile(filepath.Join(assets, imagecache.UsesFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.Join(err)
	}

	uses := append(strings.Fields(string(data)), "images/"+filepath.Base(disk))

	return errors.Join(imagecache.Record(plan.Cache, dir, uses))
}

// keepRefs links the records of the fetched images into the workload folder,
// because a supervisor removes its boot assets when it ends. A fixture or a
// workload that fetched nothing has none.
func keepRefs(dir string) error {
	for _, name := range []string{imageFile, vmImageFile} {
		err := os.Link(filepath.Join(dir, bootDir, name), filepath.Join(dir, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.Join(err)
		}
	}

	return nil
}

// supervisorEnv is the whole environment of a supervisor. It fetches nothing and
// runs no program, so the caller's other variables, such as a registry token,
// stay with the caller. The list is never nil: a nil one would inherit them all.
func supervisorEnv() []string {
	return []string{"HOME=" + os.Getenv("HOME"), "TMPDIR=" + os.Getenv("TMPDIR")}
}
