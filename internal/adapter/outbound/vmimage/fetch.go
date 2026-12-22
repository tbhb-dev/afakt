// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"
	"oras.land/oras-go/v2/registry/remote/retry"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

const (
	privateFile = 0o600
	privateDir  = 0o700

	silenceLimit  = 30 * time.Second
	manifestLimit = 4 << 20 // Manifests, indexes and image configurations.
	archiveLimit  = 1 << 30 // The VM archive, and each file in it.
	layerLimit    = 2 << 30
	imageLimit    = 4 << 30 // All the layers of one image.
	layerCount    = 128
)

var validDigest = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// Fetcher fetches images from public registries. It signs in to none.
type Fetcher struct {
	Cache     string            // The folder that every image shares.
	Progress  io.Writer         // Gets progress for a person. Nil keeps quiet.
	Transport http.RoundTripper // Nil uses the default one.
	Silence   time.Duration     // How long no byte may arrive. Zero means 30 seconds.
}

// pull fetches from one repository.
type pull struct {
	Fetcher
	meter

	name string // The reference as the caller gave it.
	repo *remote.Repository
}

func (f Fetcher) open(reference string) (*pull, error) {
	repo, err := remote.NewRepository(reference)
	// The parser's error repeats the reference, which may hold a password.
	if err != nil || repo.Reference.Reference == "" {
		return nil, fmt.Errorf("invalid image reference: %w", os.ErrInvalid)
	}

	base := f.Transport
	if base == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone() //nolint:errcheck,forcetypeassert // The standard type.
		// A resumed fetch asks for a range of the bytes as they're stored.
		transport.DisableCompression = true
		base = transport
	}

	limit := f.Silence
	if limit == 0 {
		limit = silenceLimit
	}

	var client auth.Client

	var web http.Client

	web.Transport = retry.NewTransport(&silence{base: base, limit: limit})
	client.Client, client.Cache = &web, auth.NewCache()
	client.Header = http.Header{"User-Agent": {"afakt"}}
	repo.Client = &client

	for _, path := range []string{"blobs/sha256", "partial", "refs"} {
		err = os.MkdirAll(filepath.Join(f.Cache, path), privateDir)
		if err != nil {
			return nil, errors.Join(err)
		}
	}

	var progress meter

	progress.out, progress.label = f.Progress, reference

	return &pull{Fetcher: f, name: reference, repo: repo, meter: progress}, nil
}

// resolve asks the registry which manifest the reference names now.
func (p *pull) resolve(ctx context.Context) (ocispec.Descriptor, error) {
	record := sha256.Sum256([]byte(p.name))
	path := filepath.Join(p.Cache, "refs", hex.EncodeToString(record[:]))

	desc, err := p.repo.Resolve(ctx, p.repo.Reference.Reference)
	if err != nil {
		found := classify(ctx, err)
		//nolint:gosec // A record in the private cache.
		old, readErr := os.ReadFile(path)
		if readErr == nil && validDigest.Match(old) && unreachable(ctx, err) {
			return desc, fmt.Errorf(
				"the registry can't be reached (%w). The reference was resolved "+
					"to %s before, but afakt doesn't work offline yet",
				found,
				old,
			)
		}

		return desc, fmt.Errorf("resolve: %w", found)
	}

	err = check(desc, manifestLimit)
	if err != nil {
		return desc, err
	}

	return desc, replace(path, []byte(desc.Digest.String()))
}

// check refuses a descriptor before its digest names a file.
func check(desc ocispec.Descriptor, limit int64) error {
	if !validDigest.MatchString(desc.Digest.String()) {
		return fmt.Errorf("the registry sent an invalid digest: %w", os.ErrInvalid)
	}

	if desc.Size < 0 || desc.Size > limit {
		return fmt.Errorf("%s has %d bytes and the limit is %d: %w",
			desc.Digest, desc.Size, limit, os.ErrInvalid)
	}

	return nil
}

// replace writes a file that no reader ever sees partly written.
func replace(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), "new-*")
	if err != nil {
		return errors.Join(err)
	}
	// After the rename there is nothing left here to remove.
	defer func() { _ = os.Remove(file.Name()) }()

	_, err = file.Write(data)

	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}

	return errors.Join(os.Rename(file.Name(), path))
}
