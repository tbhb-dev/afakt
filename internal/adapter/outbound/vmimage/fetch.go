// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/opencontainers/go-digest"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"
	"oras.land/oras-go/v2/registry/remote/retry"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
)

const (
	silenceLimit  = 30 * time.Second
	manifestLimit = 4 << 20 // Manifests, indexes and image configurations.
)

// Fetcher fetches images from public registries. It signs in to none.
type Fetcher struct {
	Cache     string            // The folder that every image shares.
	Progress  io.Writer         // A terminal that shows progress, or else nil.
	Transport http.RoundTripper // Nil uses the default one.
	Silence   time.Duration     // How long no byte may arrive. Zero means 30 seconds.
}

// pull fetches from one repository.
type pull struct {
	Fetcher
	meter

	name string // The reference as the caller gave it.
	repo *remote.Repository

	//exhaustruct:optional
	resolved string // The digest of the VM archive's manifest.
	//exhaustruct:optional
	layer string // The digest of its layer.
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

	web.Transport = retry.NewTransport(&registryhttp.Transport{Base: base, Limit: limit})
	client.Client, client.Cache = &web, auth.NewCache()
	client.Header = http.Header{"User-Agent": {"afakt"}}
	repo.Client = &client

	// An empty folder would put the cache in the working directory.
	if f.Cache == "" {
		return nil, errDir
	}

	err = os.MkdirAll(filepath.Join(f.Cache, "refs"), privateDir)
	if err != nil {
		return nil, errors.Join(err)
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
		if readErr == nil && validDigest.Match(old) && registryhttp.Unreachable(ctx, err) {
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

// cachedDescriptor describes the manifest that ref names by its digest, if the
// cache holds it undamaged. The registry then doesn't have to be asked, and may
// no longer have it.
func (p *pull) cachedDescriptor(ctx context.Context, ref string) (ocispec.Descriptor, bool) {
	var desc ocispec.Descriptor

	if !validDigest.MatchString(ref) {
		return desc, false
	}

	entry := Cache{Dir: p.Cache}.entry(ref)

	info, err := os.Stat(entry)
	if err != nil || info.Size() > manifestLimit {
		return desc, false
	}

	var blob Blob

	blob.Digest, blob.Size = ref, info.Size()

	if verify(ctx, entry, blob) != nil {
		return desc, false
	}

	desc.MediaType = ocispec.MediaTypeImageManifest
	desc.Digest, desc.Size = digest.Digest(ref), info.Size()

	return desc, true
}

// place puts the verified content of desc at dest, from the cache or else from
// the registry.
func (p *pull) place(
	ctx context.Context, desc ocispec.Descriptor, manifest bool, dest string,
) error {
	before := p.done

	var blob Blob

	blob.Digest, blob.Size = desc.Digest.String(), desc.Size

	source := func(ctx context.Context, offset int64) (io.ReadCloser, int64, error) {
		body, start, err := p.body(ctx, desc, manifest, offset)
		if err != nil {
			return nil, 0, classify(ctx, err)
		}

		p.done = before + start

		return &transfer{ctx: ctx, body: body, meter: &p.meter}, start, nil
	}

	err := Cache{Dir: p.Cache}.Place(ctx, blob, dest, source)
	if err != nil {
		return errors.Join(err)
	}

	// A cached part counts too.
	p.done = before + desc.Size

	return nil
}

// body opens the content of desc, from offset when the registry can do that.
func (p *pull) body(
	ctx context.Context, desc ocispec.Descriptor, manifest bool, offset int64,
) (io.ReadCloser, int64, error) {
	open := p.repo.Blobs().Fetch
	if manifest {
		open = p.repo.Manifests().Fetch
	}

	body, err := open(ctx, desc)
	if err != nil || offset == 0 {
		return body, 0, errors.Join(err)
	}

	if seeker, ok := body.(io.Seeker); ok {
		_, err = seeker.Seek(offset, io.SeekStart)
		if err == nil {
			return body, offset, nil
		}
	}

	// No ranges here: start again.
	_ = body.Close()
	body, err = open(ctx, desc)

	return body, 0, errors.Join(err)
}

// document fetches a manifest or an index to dest and decodes it.
func (p *pull) document(ctx context.Context, desc ocispec.Descriptor, dest string, into any) error {
	err := p.place(ctx, desc, true, dest)
	if err != nil {
		return err
	}

	return decode(dest, desc, into)
}

func decode(path string, desc ocispec.Descriptor, into any) error {
	//nolint:gosec // Verified content in a private folder.
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.Join(err)
	}

	// The decoder's error can repeat the registry's words.
	if json.Unmarshal(data, into) != nil {
		return fmt.Errorf("%s isn't valid JSON: %w", desc.Digest, os.ErrInvalid)
	}

	return nil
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
