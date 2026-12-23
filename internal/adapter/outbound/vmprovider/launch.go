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
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/opencontainers/go-digest"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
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

	err = prepareAssets(ctx, dir, plan, from)
	if err != nil {
		return err
	}

	// Report an incomplete folder or an unfit image here: a local supervisor's
	// log doesn't last.
	err = plan.makeImage(ctx, dir)
	if err != nil {
		return err
	}

	return keepRefs(dir)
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
	if err != nil {
		return fmt.Errorf("image %s: %w", ready.Spec.ImageRef, err)
	}

	data, err := json.Marshal(image)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(os.WriteFile(filepath.Join(dir, imageSettings), data, privateFile))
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
