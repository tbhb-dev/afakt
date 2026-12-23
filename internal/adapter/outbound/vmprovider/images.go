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
	"strconv"
	"strings"

	"github.com/opencontainers/go-digest"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	privateDir  = 0o700
	bootDir     = "boot"
	imageFile   = "image"
	vmImageFile = "vm-image"
	scratchDisk = "scratch"
	// imageSettings, in the workload directory, names the image's disk and what
	// the image says to run.
	imageSettings = "image.json"
)

type boot struct {
	Managed bool
	Assets  string
	Cache   string `json:"-"`
	Socket  string `json:"socket,omitempty"`
	Log     string `json:"log,omitempty"`
	Spec    workload.WorkloadSpec
	Key     []byte
	//exhaustruct:optional
	Client *Client `json:"client,omitempty"`
	//exhaustruct:optional
	Image imagedisk.Image `json:"-"` // The supervisor reads it from [imageSettings].
}

// Client says what a supervisor owes the command that started it and waits for
// the main process.
type Client struct {
	Remove bool // The workload goes when the command does.
}

// stageImages runs in the supervisor, in the workload directory. The caller has
// already fetched the images, so it starts no program.
func (plan boot) stageImages() (boot, error) {
	err := os.WriteFile("pid", []byte(strconv.Itoa(os.Getpid())), privateFile)
	if err != nil {
		return plan, errors.Join(err)
	}

	plan, err = plan.finished(".")
	if err != nil {
		return plan, err
	}

	data, err := os.ReadFile(imageSettings)
	if err == nil {
		err = errors.Join(json.Unmarshal(data, &plan.Image))
	}

	if err != nil || !plan.Managed {
		return plan, err
	}

	// From here on machine setup may create the only copy of a managed disk.
	return plan, errors.Join(os.WriteFile("managed", nil, privateFile))
}

// Unmanaged digest fixtures supply their own complete offline assets.
func (plan boot) offline() bool {
	return !plan.Managed && strings.Contains(plan.Spec.ImageRef, "@sha256:")
}

// prepareAssets fetches and verifies the images for the workload directory dir.
// The caller of the supervisor runs it: the worker or the command line. The
// folder is built beside its final place and renamed, so it is never half
// written.
func prepareAssets(ctx context.Context, dir string, plan boot, from source) error {
	if plan.offline() {
		return nil
	}

	partial, err := os.MkdirTemp(dir, bootDir+"-*")
	if err != nil {
		return errors.Join(err)
	}
	// After the rename there is nothing left here to remove.
	defer func() { _ = os.RemoveAll(partial) }()

	ref, err := plan.fetchImages(ctx, partial, from)
	if err != nil {
		return err
	}

	err = os.WriteFile(filepath.Join(partial, imageFile), []byte(ref), privateFile)
	if err != nil {
		return errors.Join(err)
	}

	err = os.Rename(partial, filepath.Join(dir, bootDir))
	// Another caller renamed its complete folder into place first.
	if errors.Is(err, os.ErrExist) {
		return nil
	}

	return errors.Join(err)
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

// finished returns the plan that boots from the workload directory dir. It
// refuses an assets folder that lacks a file.
func (plan boot) finished(dir string) (boot, error) {
	if !plan.offline() {
		assets, err := filepath.Abs(filepath.Join(dir, bootDir))
		if err != nil {
			return plan, errors.Join(err)
		}

		//nolint:gosec // Written by the caller in the private workload directory.
		ref, err := os.ReadFile(filepath.Join(assets, imageFile))
		if err != nil {
			return plan, fmt.Errorf("assets folder %s is not finished: %w", assets, err)
		}

		plan.Assets, plan.Spec.ImageRef = assets, string(ref)
	}

	work, err := plan.workTemplate()
	if err != nil {
		return plan, err
	}

	for _, name := range []string{"kernel", "initrd", "base", scratchDisk, work, "oci/blobs"} {
		_, err = os.Stat(filepath.Join(plan.Assets, name))
		if err != nil {
			return plan, fmt.Errorf("assets folder %s is missing %s: %w", plan.Assets, name, err)
		}
	}

	return plan, nil
}

// workTemplate names the disk that the workspace disk is cloned from.
func (plan boot) workTemplate() (string, error) {
	space := plan.Spec.Workspace
	if space == nil {
		return "workspace.ext4", nil
	}

	if filepath.Base(space.ArtifactDigest) != space.ArtifactDigest {
		return "", os.ErrInvalid
	}

	return filepath.Join("workspaces", space.ArtifactDigest+".ext4"), nil
}

// source says where the images come from. The zero value is the public registry.
type source struct {
	prefix  string // Ends the repository names with "-vm-base-ARCH" and "-base-NAME".
	fetcher vmimage.Fetcher
}

// fetchImages fills dir, a private folder, and returns the image that the
// guest runs.
func (plan boot) fetchImages(ctx context.Context, dir string, from source) (string, error) {
	prefix := cmp.Or(from.prefix, publicImages)
	arch := runtime.GOARCH
	fetcher := from.fetcher
	fetcher.Cache = plan.Cache

	reference := vmReference(prefix, arch)

	vmDigest, err := fetcher.Archive(ctx, reference, arch, dir)
	if err != nil {
		return "", fmt.Errorf("fetch workload images: %w", err)
	}

	// Kept with the workload, for "afakt workload view".
	record := strings.TrimSuffix(reference, ":latest") + "@" + vmDigest

	err = os.WriteFile(filepath.Join(dir, vmImageFile), []byte(record), privateFile)
	if err != nil {
		return "", errors.Join(err)
	}

	for _, template := range []string{scratchDisk, "workspace.ext4", "workspaces"} {
		err = os.Symlink(filepath.Join(plan.Assets, template), filepath.Join(dir, template))
		if err != nil {
			return "", errors.Join(err)
		}
	}

	base, builtIn := builtInBase(plan.Spec.ImageRef)
	if !builtIn {
		// The operator's own layout holds any other image.
		return plan.Spec.ImageRef, errors.Join(
			os.Symlink(filepath.Join(plan.Assets, "oci"), filepath.Join(dir, "oci")),
		)
	}

	digest, err := fetcher.Image(ctx, baseReference(prefix, base), arch, filepath.Join(dir, "oci"))
	if err != nil {
		return "", fmt.Errorf("fetch workload images: %w", err)
	}

	return base + "@" + digest, nil
}
