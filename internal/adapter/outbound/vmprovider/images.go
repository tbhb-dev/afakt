// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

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

	"github.com/distribution/reference"
	"oras.land/oras-go/v2/errdef"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
	"go.tbhb.dev/afakt/internal/support/errs"
)

const (
	privateFile = 0o600
	privateDir  = 0o700
	bootDir     = "boot"
	imageFile   = "image"
	vmImageFile = "vm-image"
	scratchDisk = "scratch"
	// signedInitrd, in the boot folder, has the guest's key until its sign-in.
	signedInitrd = "initrd.signed"
	// imageSettings, in the workload directory, names the image's disk and what
	// the image says to run.
	imageSettings = "image.json"
)

type boot struct {
	Managed   bool
	Assets    string
	Templates string `json:"-"`
	Cache     string `json:"-"`
	Socket    string `json:"socket,omitempty"`
	Log       string `json:"log,omitempty"`
	Spec      workload.WorkloadSpec
	Key       []byte
	//exhaustruct:optional
	Client *Client `json:"client,omitempty"`
	//exhaustruct:optional
	Model *Model `json:"model,omitempty"` // Nil without an LLM profile.
	//exhaustruct:optional
	Image imagedisk.Image `json:"-"` // The supervisor reads it from [imageSettings].
}

// Client says what a supervisor owes the command that started it and waits for
// the main process.
type Client struct {
	Remove bool // The workload goes when the command does.

	// Worker is the name used to lock the supervisor slot.
	//exhaustruct:optional
	Worker string `json:"-"`
}

func writeBoot(dir string, plan boot) error {
	//nolint:musttag // Private supervisor schema uses shared workload types.
	data, err := json.Marshal(plan)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(atomicfile.Replace(filepath.Join(dir, "spec"), data))
}

// Unmanaged digest fixtures supply their own complete offline assets.
func (plan boot) offline() bool {
	return !plan.Managed && strings.HasPrefix(plan.Spec.ImageRef, "alpine@sha256:")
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

// finished returns the plan that boots from the workload directory dir. It
// refuses an assets folder that lacks a file, or whose scratch disk holds data.
func (plan boot) finished(dir string) (boot, error) {
	plan.Templates = plan.Assets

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

	for _, file := range []struct{ folder, name string }{
		{plan.Assets, "kernel"},
		{plan.Assets, "initrd"},
		{plan.Assets, baseDisk},
		{plan.Assets, "oci/blobs"},
		{plan.Templates, scratchDisk},
		{plan.Templates, work},
	} {
		_, err = os.Stat(filepath.Join(file.folder, file.name))
		if err != nil {
			return plan, fmt.Errorf(
				"assets folder %s is missing %s: %w", file.folder, file.name, err,
			)
		}
	}

	err = checkScratch(filepath.Join(plan.Templates, scratchDisk))
	if err != nil {
		return plan, err
	}

	return plan, nil
}

// checkScratch refuses a disk with data on it, because every workload starts
// with a copy of it.
func checkScratch(path string) error {
	empty, err := blankDisk(path)
	if err == nil && !empty {
		err = errUsed
	}

	if err != nil {
		return fmt.Errorf("scratch disk %s: %w", path, err)
	}

	return nil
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

// cachedBlob is the path of a digest in the cache.
func cachedBlob(digest string) string {
	return "blobs/" + strings.TrimPrefix(digest, "sha256:")
}

// source says where the images come from. The zero value is the public registry.
type source struct {
	prefix  string // Ends the repository names of the base images with "-base-NAME".
	vm      string // Only tests set another VM image than the pinned one.
	fetcher vmimage.Fetcher
	pull    func(ctx context.Context, reference string) (string, error) // Provider.PullImage.
}

// fetchImages fills dir, a private folder, and returns the image that the
// guest runs.
func (plan boot) fetchImages(ctx context.Context, dir string, from source) (string, error) {
	from.prefix = cmp.Or(from.prefix, publicImages)
	from.fetcher.Cache = plan.Cache

	defer from.fetcher.Progress.Finish()

	var image string

	err := together(ctx,
		func(ctx context.Context) error { return fetchVM(ctx, dir, from.vm, from.fetcher) },
		func(ctx context.Context) error {
			var err error

			image, err = plan.fetchContainer(ctx, dir, from)

			return err
		})
	if err != nil {
		return "", err
	}

	return image, nil
}

// together runs the tasks at the same time. The first error stops the others,
// and it returns that error once every task has ended.
func together(ctx context.Context, tasks ...func(context.Context) error) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	results := make(chan error, len(tasks))
	for _, task := range tasks {
		go func() { results <- task(ctx) }()
	}

	var first error

	for range tasks {
		err := <-results
		if err != nil && first == nil {
			first = err

			stop()
		}
	}

	return first
}

// fetchContainer puts the layout of the container image into dir and returns the
// image's name.
func (plan boot) fetchContainer(ctx context.Context, dir string, from source) (string, error) {
	layout := filepath.Join(dir, "oci")
	base, builtIn := builtInBase(plan.Spec.ImageRef)
	name, target := base, baseReference(from.prefix, base)

	if !builtIn {
		name, _, _ = strings.Cut(plan.Spec.ImageRef, "@")
		target = plan.Spec.ImageRef
	}

	if reference, private := workload.PrivateReference(plan.Spec.ImageRef); private {
		fetch := from.fetchPrivate
		if plan.Client != nil && plan.Client.Worker != "" {
			fetch = from.fetchCached
		}

		digest, err := fetch(ctx, layout, target, reference)
		if err != nil {
			return "", err
		}

		return name + "@" + digest, nil
	}

	digest, err := from.fetcher.Image(ctx, target, runtime.GOARCH, layout)
	if err != nil {
		return "", fmt.Errorf("fetch workload images: %w", err)
	}

	return name + "@" + digest, nil
}

// fetchPrivate puts the layout of afakt's private image into the folder layout and
// returns the digest of the platform's manifest. The cache only knows that content is
// whole, so each call asks the server which digest is signed, and takes that digest
// and no other from the cache. An error of its own starts with image.
func (from source) fetchPrivate(
	ctx context.Context, layout, image, reference string,
) (string, error) {
	if from.pull == nil {
		return "", fmt.Errorf("%s: only afakt workload create and run can start this image: %w",
			image, workload.ErrUnsupported)
	}

	from.fetcher.Progress.Say("The afakt server is downloading the image.")

	signed, err := from.pull(ctx, reference)
	if err != nil {
		return "", naming(image, err)
	}

	fetcher := from.fetcher
	fetcher.CacheOnly = true

	digest, err := fetcher.Image(ctx, workload.PrivateImage+"@"+signed, runtime.GOARCH, layout)
	if errors.Is(err, vmimage.ErrNotCached) {
		return "", naming(image, &errs.CodeError{Code: "image-cache-differs", Message: "The " +
			"server downloaded the image, but it isn't in this command's cache, " + fetcher.Cache +
			". Start afakt server and this command with the same HOME."})
	}

	return digest, errors.Join(err)
}

// naming puts image in front of the message of a coded error, which is all that a
// command shows. Another error stays as it is, so that an interruption stays one.
func naming(image string, err error) error {
	coded, ok := errors.AsType[*errs.CodeError](err)
	if !ok {
		return err
	}

	return &errs.CodeError{Code: coded.Code, Message: image + ": " + coded.Message}
}

// fetchCached puts the layout of afakt's private image into layout from the cache
// alone, without a request to the server or the registry. Only a named worker uses it.
func (from source) fetchCached(ctx context.Context, layout, image, _ string) (string, error) {
	fetcher := from.fetcher
	fetcher.CacheOnly = true

	digest, err := fetcher.Image(ctx, image, runtime.GOARCH, layout)
	if errors.Is(err, vmimage.ErrNotCached) {
		return "", fmt.Errorf("%s: the image isn't in this computer's cache, %s: %w",
			image, fetcher.Cache, err)
	}

	return digest, errors.Join(err)
}

// fetchVM puts the files of the VM image into dir, with the records of what it
// fetched. An empty reference means the image that this build is pinned to.
func fetchVM(ctx context.Context, dir, reference string, fetcher vmimage.Fetcher) error {
	if reference == "" {
		pinned, err := vmimage.Pinned(runtime.GOARCH)
		if err != nil {
			return errors.Join(err)
		}

		reference = pinned
	}

	manifest, layer, err := fetcher.Archive(ctx, reference, runtime.GOARCH, dir)
	if errors.Is(err, errdef.ErrNotFound) {
		return fmt.Errorf("the registry no longer has the VM image that this afakt boots, "+
			"%s: install a newer afakt: %w", reference, err)
	}

	if err != nil {
		return fmt.Errorf("fetch workload images: %w", err)
	}

	// Kept with the workload, for "afakt workload view".
	err = os.WriteFile(filepath.Join(dir, vmImageFile), []byte(reference), privateFile)
	if err != nil {
		return errors.Join(err)
	}

	// The VM image stays in the cache while the workload uses it.
	uses := cachedBlob(manifest) + "\n" + cachedBlob(layer)

	return errors.Join(
		os.WriteFile(filepath.Join(dir, imagecache.UsesFile), []byte(uses), privateFile),
	)
}

const publicImages = "ghcr.io/tbhb-dev/afakt"

var errImageRef = errors.New("invalid image reference")

// NormalizeImage turns a Docker-style image reference into a canonical registry
// reference with a tag or digest. The error never repeats raw.
func NormalizeImage(raw string) (string, error) {
	ref, err := reference.ParseDockerRef(raw)
	if err != nil {
		return "", fmt.Errorf("%w; e.g. debian:stable: %w", errImageRef, os.ErrInvalid)
	}

	return ref.String(), nil
}

// baseReference names the newest published base image of a distribution. Unlike
// the VM image, it's an ordinary container image that fits every afakt.
func baseReference(prefix, base string) string { return prefix + "-base-" + base + ":latest" }

// builtInBase says which published base image a workload's image name asks for,
// if it asks for one.
func builtInBase(image string) (string, bool) {
	switch image {
	case "", "alpine", "base-alpine", publicImages + "-base-alpine:latest":
		return "alpine", true
	case "ubuntu", "base-ubuntu", publicImages + "-base-ubuntu:latest":
		return "ubuntu", true
	}

	return "", false
}
