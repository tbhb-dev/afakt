// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/distribution/reference"
	"oras.land/oras-go/v2/errdef"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagecache"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/errs"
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
	Assets    string
	Templates string `json:"-"`
	Cache     string `json:"-"`
	Socket    string `json:"socket,omitempty"`
	Link      string `json:"link,omitempty"`
	Log       string `json:"log,omitempty"`
	Spec      workloads.WorkloadSpec
	Key       []byte
	//exhaustruct:optional
	Client *Client `json:"client,omitempty"`
	//exhaustruct:optional
	Model *Model `json:"model,omitempty"` // Nil without an LLM profile.
	//exhaustruct:optional
	Managed bool `json:"managed,omitempty"` // A workload from the server.
	//exhaustruct:optional
	records *recorder // The supervisor's, for a managed one.
	//exhaustruct:optional
	Image imagedisk.Image `json:"-"` // The supervisor reads it from [imageSettings].
}

// Client says what a supervisor owes the worker that started it.
type Client struct {
	Remove bool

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

// Digest fixtures supply their own complete offline assets.
func (plan boot) offline() bool {
	return strings.HasPrefix(plan.Spec.ImageRef, "alpine@sha256:")
}

// prepareAssets fetches and verifies the images for the workload directory dir.
// The caller of the supervisor runs it. The folder is built beside its final
// place and renamed, so it is never half written.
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

	return errors.Join(os.Rename(partial, filepath.Join(dir, bootDir)))
}

// finished returns the plan that boots from the workload directory dir. It
// refuses an assets folder that lacks a file.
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

	for _, file := range []struct{ folder, name string }{
		{plan.Assets, "kernel"},
		{plan.Assets, "initrd"},
		{plan.Assets, baseDisk},
		{plan.Assets, "oci/blobs"},
		{plan.Templates, scratchDisk},
		{plan.Templates, workspaceDisk},
	} {
		_, err := os.Stat(filepath.Join(file.folder, file.name))
		if err != nil {
			return plan, fmt.Errorf(
				"assets folder %s is missing %s: %w", file.folder, file.name, err,
			)
		}
	}

	return plan, nil
}

// checkScratch refuses a template with data on it, because every workload starts
// with a copy of it. The supervisor checks that copy.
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

// cachedBlob is the path of a digest in the cache.
func cachedBlob(digest string) string {
	return "blobs/" + strings.TrimPrefix(digest, "sha256:")
}

// source says where the images come from. The zero value is the public registry.
type source struct {
	prefix  string // Ends the repository names of the base images with "-base-NAME".
	vm      string // Only tests set another VM image than the pinned one.
	vmFile  string // A local VM image archive, in place of the pinned image.
	fetcher vmimage.Fetcher
	pull    func(ctx context.Context, reference string) (string, error) // Provider.PullImage.
	// server has the private image of the instance that a named worker prepares. It's nil at
	// its boot, when the cache has the image.
	server workloads.InstanceImage
	pulled *atomic.Int64 // How many bytes of it the server has.
}

// fetchImages fills dir, a private folder, and returns the image that the
// guest runs.
func (plan boot) fetchImages(ctx context.Context, dir string, from source) (string, error) {
	from.prefix = cmp.Or(from.prefix, publicImages)
	from.fetcher.Cache = plan.Cache

	defer from.fetcher.Progress.Finish()

	var image string

	err := together(ctx,
		func(ctx context.Context) error {
			return fetchVM(ctx, dir, from.vm, from.vmFile, from.fetcher)
		},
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

	if reference, private := domain.PrivateReference(plan.Spec.ImageRef); private {
		fetch := from.fetchPrivate
		if plan.Managed || plan.Client != nil && plan.Client.Worker != "" {
			fetch = from.fetchCached
		}

		if from.server != nil {
			fetch = from.fetchServed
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
			image, workloads.ErrUnsupported)
	}

	from.fetcher.Progress.Say("The afakt server is downloading the image.")

	signed, err := from.pull(ctx, reference)
	if err != nil {
		return "", naming(image, err)
	}

	fetcher := from.fetcher
	fetcher.CacheOnly = true

	digest, err := fetcher.Image(ctx, workloads.PrivateImage+"@"+signed, runtime.GOARCH, layout)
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
// alone, without a request to the server or the registry. A named worker boots with it, once
// [source.fetchServed] has filled the cache.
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

// fetchServed has the server pull the private image with digest, puts the files that the
// cache lacks into it from the server, and puts the image's layout into layout. The worker
// trusts only digest, which the preparation of its own instance has: the manifest has to
// match it, and each file the manifest.
func (from source) fetchServed(
	ctx context.Context, layout, image, digest string,
) (string, error) {
	files, err := from.pullServed(ctx)
	if err != nil {
		return "", err
	}

	fetcher := from.fetcher
	fetcher.Parts = served{image: from.server, sizes: files}

	got, err := fetcher.Image(ctx, workloads.PrivateImage+"@"+digest, runtime.GOARCH, layout)
	if err == nil || ctx.Err() != nil {
		return got, errors.Join(err)
	}

	// An error of the server's file says why already.
	if _, known := errors.AsType[*workloads.ImageError](err); !known {
		err = errors.Join(&workloads.ImageError{
			Kind: workloads.ErrImagePull, Reason: servedReason(err),
		}, err)
	}

	return "", fmt.Errorf("%s: %w", image, err)
}

// pullServed waits until the server has the image, and returns the sizes of its files.
func (from source) pullServed(ctx context.Context) (map[string]int64, error) {
	for {
		pull, err := from.server.Pull(ctx, runtime.GOARCH)
		if err != nil {
			return nil, errors.Join(err)
		}

		from.pulled.Store(pull.Progress)

		if pull.Done {
			sizes := make(map[string]int64, len(pull.Files))
			for _, file := range pull.Files {
				sizes[file.Digest] = file.Size
			}

			return sizes, nil
		}

		// The server holds each answer, so this only keeps a fast one from a busy loop.
		select {
		case <-ctx.Done():
			return nil, errors.Join(ctx.Err())
		case <-time.After(followDelay):
		}
	}
}

// servedReason says in fixed words why a file from the server didn't make it into the cache.
func servedReason(err error) string {
	switch {
	case errors.Is(err, syscall.ENOSPC):
		return "the disk is full"
	case errors.Is(err, vmimage.ErrMismatch), errors.Is(err, vmimage.ErrShort):
		return "the transfer from the server was interrupted or damaged"
	default:
		return "the download from the server failed"
	}
}

// served gives the fetcher the files of the image from the server.
type served struct {
	image workloads.InstanceImage
	sizes map[string]int64
}

// Size returns the size that the server lists for a file.
func (s served) Size(digest string) (int64, bool) {
	size, known := s.sizes[digest]

	return size, known
}

// Open opens a file on the server.
func (s served) Open(ctx context.Context, digest string) (io.ReadCloser, error) {
	file, err := s.image.Open(ctx, digest)

	return file, errors.Join(err)
}

// fetchVM puts the files of the VM image into dir, with the records of what it
// fetched. A non-empty localFile unpacks that archive instead of fetching. An
// empty reference means the image that this build is pinned to.
func fetchVM(
	ctx context.Context, dir, reference, localFile string, fetcher vmimage.Fetcher,
) error {
	if localFile != "" {
		return unpackLocalVM(dir, localFile)
	}

	if reference == "" {
		pinned, err := vmimage.Pinned(osdrivers.VMImageName(runtime.GOARCH))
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

	// Kept with the workload, for inspection.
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

// unpackLocalVM extracts a local VM archive into dir and records its path for
// inspection. It writes no cache-uses record because the archive isn't cached.
func unpackLocalVM(dir, path string) error {
	err := vmimage.Unpack(path, runtime.GOARCH, dir)
	if err != nil {
		return fmt.Errorf("local VM image %s: %w", path, err)
	}

	// Kept with the workload, for inspection.
	return errors.Join(os.WriteFile(filepath.Join(dir, vmImageFile), []byte(path), privateFile))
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
