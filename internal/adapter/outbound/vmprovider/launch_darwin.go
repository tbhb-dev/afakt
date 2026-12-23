// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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
