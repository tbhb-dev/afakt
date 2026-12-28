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
	"runtime"
	"strings"
	"syscall"

	"oras.land/oras-go/v2/errdef"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// imageAccount is the one whose token reads the private image.
const imageAccount = "tbhb-agent"

// The errortype analyzer needs these to know how the package uses the types.
var (
	_ error = syscall.Errno(0)
	_ error = (*fs.PathError)(nil)
)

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

// Fetch puts the image for this computer's CPU type into the folder cache. The caller keeps the
// cleanup away from it. The reference is a tag or a digest. Fetch returns the digest that it
// stands for, whose signature Verify has checked. Its errors have only fixed words, because the
// cause can quote the registry, a certificate, or an address.
func (p Private) Fetch(
	ctx context.Context, token port.SecretValue, cache, reference string,
) (string, error) {
	// Only the cache is wanted, and not the image's layout.
	layout, err := os.MkdirTemp("", "afakt-image-*")
	if err != nil {
		return "", p.failure(err)
	}
	defer func() { _ = os.RemoveAll(layout) }()

	var signed string

	fetcher := p.Fetcher
	fetcher.Cache = cache
	fetcher.Credential.Username, fetcher.Credential.Password = imageAccount, string(token.Reveal())
	fetcher.Verify = func(ctx context.Context, digest string, bundles [][]byte) error {
		signed = digest

		return p.Verify(ctx, digest, bundles, filepath.Join(cache, "sigstore"))
	}

	separator := ":"
	if strings.Contains(reference, ":") { // Only a digest has one.
		separator = "@"
	}

	_, err = fetcher.Image(ctx, workload.PrivateImage+separator+reference, runtime.GOARCH, layout)
	if err != nil {
		return "", p.failure(err)
	}

	return signed, nil
}

func (p Private) failure(err error) *workload.ImageError {
	kind, reason := workload.ErrImagePull, "the registry or the download failed"

	switch {
	case errors.Is(err, p.Signature), errors.Is(err, ErrTooManySignatures),
		errors.Is(err, ErrSignatureGone):
		kind, reason = workload.ErrImageUnsigned, ""
	case errors.Is(err, errdef.ErrNotFound):
		kind, reason = workload.ErrImageNotFound, ""
	case errors.Is(err, registryhttp.ErrRefused):
		kind, reason = workload.ErrImageRefused, ""
	case errors.Is(err, p.Root):
		reason = "Sigstore's trusted root can't be loaded"
	case errors.Is(err, registryhttp.ErrOrigin):
		reason = "the registry asked for the sign-in at another address"
	case errors.Is(err, faults.ErrSilent), errors.Is(err, io.ErrUnexpectedEOF),
		errors.Is(err, ErrMismatch), errors.Is(err, ErrShort):
		reason = "the transfer was interrupted or damaged"
	case errors.Is(err, syscall.ENOSPC):
		reason = "the disk is full"
	case errors.As(err, new(*fs.PathError)):
		reason = "the cache can't be used"
	}

	return &workload.ImageError{Kind: kind, Reason: reason}
}
