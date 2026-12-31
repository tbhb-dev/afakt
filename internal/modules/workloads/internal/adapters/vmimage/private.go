// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/opencontainers/go-digest"
	"oras.land/oras-go/v2/errdef"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/registryhttp"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

// imageAccount is the one whose token reads the private image.
const imageAccount = "tbhb-agent"

// The errortype analyzer needs these to know how the package uses the types.
var (
	_ error = syscall.Errno(0)
	_ error = (*fs.PathError)(nil)
)

// Token is the secret that reads the private image.
type Token interface {
	// Reveal returns the bytes of the token.
	Reveal() []byte
}

// Private downloads afakt's private image, after it has checked who signed it.
type Private struct {
	// Fetcher has what every download shares. Fetch sets the cache, the sign-in, and the check.
	Fetcher Fetcher
	// Verify checks who signed the image with this digest. It keeps its own files in trustDir.
	Verify func(ctx context.Context, digest string, bundles [][]byte, trustDir string) error
	// Signature is the error of Verify for an image without a good signature, and Root the
	// one for a check that couldn't start.
	Signature, Root error
}

// Fetch puts the image for the CPU type arch into the folder cache. The caller keeps the
// cleanup away from it. The reference is a tag or a digest. Fetch returns the digest that it
// stands for, whose signature Verify has checked, and the image's files. watch gets what says
// how many bytes are there, before the first one arrives. Its errors have only fixed words,
// because the cause can quote the registry, a certificate, or an address.
func (p Private) Fetch(
	ctx context.Context, token Token, cache, reference, arch string,
	watch func(done func() int64),
) (workloads.SignedImage, error) {
	var none workloads.SignedImage

	// Only the cache is wanted, and not the image's layout.
	layout, err := os.MkdirTemp("", "afakt-image-*")
	if err != nil {
		return none, p.failure(err)
	}
	defer func() { _ = os.RemoveAll(layout) }()

	var signed string

	fetcher := p.Fetcher
	fetcher.Cache = cache
	fetcher.Progress = new(Progress)
	watch(fetcher.Progress.Done)
	fetcher.Credential.Username, fetcher.Credential.Password = imageAccount, string(token.Reveal())
	fetcher.Verify = func(ctx context.Context, digest string, bundles [][]byte) error {
		signed = digest

		return p.Verify(ctx, digest, bundles, filepath.Join(cache, "sigstore"))
	}

	separator := ":"
	if strings.Contains(reference, ":") { // Only a digest has one.
		separator = "@"
	}

	_, err = fetcher.Image(ctx, workloads.PrivateImage+separator+reference, arch, layout)
	if err != nil {
		return none, p.failure(err)
	}

	// The layout has a copy of each file of the image, named by its digest.
	files, err := os.ReadDir(filepath.Join(layout, "blobs", "sha256"))
	if err != nil {
		return none, p.failure(err)
	}

	image := workloads.SignedImage{Digest: signed, Parts: make([]workloads.ImageFile, len(files))}

	for i, file := range files {
		info, err := file.Info()
		if err != nil {
			return none, p.failure(err)
		}

		image.Parts[i] = workloads.ImageFile{Digest: "sha256:" + file.Name(), Size: info.Size()}
	}

	return image, nil
}

// Open opens a file of an image in the folder cache. part is a checked digest, because it names
// the file, and Open checks neither it nor the content again. It needs no lock of the cache:
// an open file stays readable after a cleanup removed it.
func (p Private) Open(cache, part string) (workloads.ImagePart, error) {
	var none workloads.ImagePart

	entry := Cache{Dir: cache}.entry(part)

	file, err := openRegular(entry, os.O_RDONLY)
	if errors.Is(err, fs.ErrNotExist) {
		return none, &workloads.ImageError{Kind: workloads.ErrImageNotFound, Reason: ""}
	}

	if err != nil {
		return none, p.failure(err)
	}

	mediaType := ""

	info, err := file.Stat()
	if err == nil && info.Size() <= manifestLimit {
		var desc ocispec.Descriptor

		desc.Digest, desc.Size = digest.Digest(part), info.Size()
		mediaType = cachedMediaType(entry, desc)
	}

	return workloads.ImagePart{ReadSeekCloser: file, MediaType: mediaType}, nil
}

func (p Private) failure(err error) *workloads.ImageError {
	kind, reason := workloads.ErrImagePull, "the registry or the download failed"

	switch {
	case errors.Is(err, p.Signature), errors.Is(err, ErrTooManySignatures),
		errors.Is(err, ErrSignatureGone):
		kind, reason = workloads.ErrImageUnsigned, ""
	case errors.Is(err, errdef.ErrNotFound):
		kind, reason = workloads.ErrImageNotFound, ""
	case errors.Is(err, registryhttp.ErrRefused):
		kind, reason = workloads.ErrImageRefused, ""
	case errors.Is(err, p.Root):
		reason = "Sigstore's trusted root can't be loaded"
	case errors.Is(err, registryhttp.ErrOrigin):
		reason = "the registry asked for the sign-in at another address"
	case errors.Is(err, retry.ErrSilent), errors.Is(err, io.ErrUnexpectedEOF),
		errors.Is(err, ErrMismatch), errors.Is(err, ErrShort):
		reason = "the transfer was interrupted or damaged"
	case errors.Is(err, syscall.ENOSPC):
		reason = "the disk is full"
	case errors.As(err, new(*fs.PathError)):
		reason = "the cache can't be used"
	}

	return &workloads.ImageError{Kind: kind, Reason: reason}
}
