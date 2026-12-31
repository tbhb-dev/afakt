// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/modules/faults"
	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/registryhttp"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

// DownloadLimit is how long the download of one part of an image may take.
const DownloadLimit = 6 * time.Hour // A slow download that still moves may go on.

const (
	silenceLimit  = 30 * time.Second
	resolveLimit  = 2 * time.Minute // Enough for fetchTries silent tries, or for the absent ones.
	fetchTries    = 3
	manifestLimit = 4 << 20 // Manifests, indexes and image configurations.
	// The tries of retry for what's absent. Their waits double, 62 seconds in all.
	absentTries, absentWait, absentLongest = 6, 2 * time.Second, 32 * time.Second
)

var (
	// ErrNoVerify means that a sign-in has no signature check: Credential was set
	// without Verify, or for Archive.
	ErrNoVerify = errors.New("a sign-in needs a signature check")
	// ErrCredential means that Credential has a refresh or access token.
	ErrCredential = errors.New("the sign-in accepts only a user name and a password")
	// ErrNotCached means that a CacheOnly fetch found a part missing or damaged.
	ErrNotCached = errors.New("the cache doesn't have the whole image")
)

// Fetcher fetches images from registries. Without a Credential, it signs in to none.
type Fetcher struct {
	Cache     string            // The folder that every image shares.
	Progress  *Progress         // Shared by fetches at the same time. Nil shows none.
	Transport http.RoundTripper // Nil uses the default one.
	Silence   time.Duration     // How long no byte may arrive. Zero means 30 seconds.
	Reporter  faults.Reporter   // Gets each fault. Fetches at the same time share it. Nil drops them.
	Telemetry *retry.Telemetry  // Records each call to the registry. Nil records nothing.
	// Verify gets the digest that the reference stands for and the Sigstore bundles
	// beside it, before any part of the image arrives. Nil checks no signature.
	Verify func(ctx context.Context, digest string, bundles [][]byte) error
	// Credential signs in to the registry of the reference, and nowhere else.
	Credential auth.Credential
	// CacheOnly takes every part from the cache and sends no request. The cache has
	// no signatures, so with Verify there's nothing to take.
	CacheOnly bool
	// Published says that afakt itself names the reference, as a tag that it
	// publishes or an image that it pins. A "not found" for it gets more tries.
	Published bool
	// Parts, if set, gives each part that the cache lacks, and no request goes to the
	// registry. The reference then has to name a digest, and nothing checks a signature.
	Parts Parts
}

// Parts gives the files of one image in place of a registry. The digest of the reference
// and the manifests under it say which files are asked for, and how long each one is.
type Parts interface {
	// Size returns the size of the file that the reference names, which nothing else says.
	// It's only a limit and a hint, because the content has to match the digest anyway.
	Size(digest string) (int64, bool)
	// Open opens the file with digest.
	Open(ctx context.Context, digest string) (io.ReadCloser, error)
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

	var client auth.Client

	client.Client = retry.NewHTTPClient(f.Transport, cmp.Or(f.Silence, silenceLimit))
	client.Cache = auth.NewCache()

	// oras-go would also sign in at another public host, or on another port. Every
	// request goes through here, also those of a later try or after a redirect.
	if f.Credential != auth.EmptyCredential {
		if f.Verify == nil {
			return nil, ErrNoVerify
		}

		// A user and a password travel in a header, which SignIn guards. oras-go would
		// send a refresh token in a body, and nothing looks there.
		if f.Credential.RefreshToken != "" || f.Credential.AccessToken != "" {
			return nil, ErrCredential
		}

		client.Credential = auth.StaticCredential(repo.Reference.Host(), f.Credential)
		web := client.Client
		web.Transport = &registryhttp.SignIn{Base: web.Transport, Host: repo.Reference.Host()}
	}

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

	progress.line = f.Progress
	if progress.line == nil {
		progress.line = new(Progress)
	}

	return &pull{Fetcher: f, name: reference, repo: repo, meter: progress}, nil
}

// limits are the limits of one operation. fault is what it means if they pass.
func (p *pull) limits(
	operation string,
	limit time.Duration,
	fault faults.FailureMode,
) retry.Options {
	return retry.Options{
		Operation: operation,
		Subject:   p.repo.Reference.Registry,
		Limit:     limit,
		Tries:     fetchTries,
		Again: []faults.FailureMode{
			workloadfaults.ImageRegistryUnreachable(),
			workloadfaults.ImageDownloadSlow(),
		},
		Fault:     fault,
		Reporter:  p.Reporter,
		Telemetry: p.Telemetry,
	}
}

// absent says whether the registry answered that it doesn't have something.
func absent(err error) bool {
	return errors.Is(err, errdef.ErrNotFound) || errors.Is(err, ErrSignatureGone)
}

// retry runs try within the limits. With there, the registry has what try asks
// for, because a manifest names it or afakt publishes it, and a "not found"
// then gets more tries. ghcr.io can say that for some minutes about what it has.
// After the last try, the error is as it is without those tries.
func (p *pull) retry(
	ctx context.Context, limits retry.Options, there bool, try func(context.Context) error,
) error {
	err := retry.Retry(ctx, limits, try)
	if !there || !absent(err) {
		return errors.Join(err)
	}

	limits.Tries, limits.FirstWait, limits.LongestWait = absentTries, absentWait, absentLongest

	var last error

	err = retry.Retry(ctx, limits, func(ctx context.Context) error {
		last = try(ctx)
		if absent(last) {
			return faults.Wrap(workloadfaults.ImageRegistryUnreachable(), limits.Subject, last)
		}

		return last
	})
	if absent(err) {
		return last
	}

	return errors.Join(err)
}

// resolve asks the registry which manifest the reference names now.
func (p *pull) resolve(ctx context.Context) (ocispec.Descriptor, error) {
	record := sha256.Sum256([]byte(p.name))
	path := filepath.Join(p.Cache, "refs", hex.EncodeToString(record[:]))

	var desc ocispec.Descriptor

	limits := p.limits("vmimage.resolve", resolveLimit, workloadfaults.ImageRegistryUnreachable())

	err := p.retry(ctx, limits, p.Published, func(ctx context.Context) error {
		var err error

		desc, err = p.ask(ctx, path)

		return err
	})
	if err == nil {
		err = check(desc, manifestLimit)
	}

	if err == nil {
		err = atomicfile.Replace(path, []byte(desc.Digest.String()))
	}

	return desc, errors.Join(err)
}

// ask resolves the reference once. The file at path has the last answer.
func (p *pull) ask(ctx context.Context, path string) (ocispec.Descriptor, error) {
	desc, err := p.repo.Resolve(ctx, p.repo.Reference.Reference)
	if err == nil {
		return desc, nil
	}

	failure := classify(ctx, err)
	old, readErr := atomicfile.Read(path)

	switch {
	case !registryhttp.Unreachable(ctx, err):
		failure = fmt.Errorf("resolve: %w", failure)
	case readErr == nil && validDigest.Match(old):
		failure = fmt.Errorf("the registry can't be reached (%w). The reference was resolved "+
			"to %s before, but afakt doesn't work offline yet", failure, old)
	}

	return desc, p.unanswered(ctx, err, failure)
}

// unanswered names the fault in failure if no registry answered. Only raw, the
// client's own error, shows that. A fault that failure already names stays.
func (p *pull) unanswered(ctx context.Context, raw, failure error) error {
	if registryhttp.Unreachable(ctx, raw) {
		failure = faults.Wrap(
			workloadfaults.ImageRegistryUnreachable(),
			p.repo.Reference.Registry,
			failure,
		)
	}

	return errors.Join(failure)
}

// place puts the verified content of desc at dest, from the cache or else from
// the registry.
func (p *pull) place(
	ctx context.Context, desc ocispec.Descriptor, manifest bool, dest string,
) error {
	before, registry := p.done, p.repo.Reference.Registry

	var blob Blob

	blob.Digest, blob.Size = desc.Digest.String(), desc.Size

	source := p.source(desc, manifest, before)

	cache := Cache{Dir: p.Cache}
	download := func() error {
		limits := p.limits("vmimage.download", DownloadLimit, workloadfaults.ImageDownloadSlow())

		// A manifest names desc, or resolve just found it.
		return p.retry(ctx, limits, true, func(ctx context.Context) error {
			err := cache.Place(ctx, blob, dest, source)
			if errors.Is(err, ErrShort) { // The connection can also end without an error.
				err = faults.Wrap(workloadfaults.ImageDownloadSlow(), registry, err)
			}

			return err
		})
	}

	// A part that the cache has needs no call.
	entry := cache.entry(blob.Digest)

	err := give(ctx, entry, dest, blob)

	switch {
	case err != nil && p.CacheOnly:
		err = notCached(ctx, entry, err)
	case err != nil:
		err = p.fetch(ctx, blob.Digest, err, download)
	}

	if err != nil {
		return err
	}

	used(entry)

	// A cached part counts too.
	p.move(before+desc.Size, false)

	return nil
}

// source opens the content of desc, from Parts or from the registry. before is how much of
// the image is there.
func (p *pull) source(desc ocispec.Descriptor, manifest bool, before int64) Source {
	registry := p.repo.Reference.Registry

	return func(ctx context.Context, offset int64) (io.ReadCloser, int64, error) {
		if p.Parts != nil {
			return p.part(ctx, desc.Digest.String(), before)
		}

		body, start, err := p.body(ctx, desc, manifest, offset)
		if err != nil {
			failure := classify(ctx, err)
			if errors.Is(failure, retry.ErrSilent) {
				failure = faults.Wrap(workloadfaults.ImageDownloadSlow(), registry, failure)
			}

			return nil, 0, p.unanswered(ctx, err, failure)
		}

		p.move(before+start, false)

		return &transfer{ctx, body, registry, &p.meter}, start, nil
	}
}

// part opens a file from Parts, from its start. before is how much of the image is there.
func (p *pull) part(
	ctx context.Context,
	digest string,
	before int64,
) (io.ReadCloser, int64, error) {
	body, err := p.Parts.Open(ctx, digest)
	if err != nil {
		return nil, 0, errors.Join(err)
	}

	p.move(before, false)

	return &transfer{ctx, body, "the afakt server", &p.meter}, 0, nil
}

// notCached says why the cache didn't give an entry: ErrNotCached if it's missing or
// damaged, and else the error of the disk or of ctx.
func notCached(ctx context.Context, entry string, why error) error {
	_, err := os.Lstat(entry)

	switch {
	case ctx.Err() != nil:
		return errors.Join(ctx.Err())
	case errors.Is(err, fs.ErrNotExist), errors.Is(why, ErrMismatch):
		return ErrNotCached
	}

	return why
}

// fetch downloads a part that the cache couldn't give. If the saved copy was
// damaged, it reports that.
func (p *pull) fetch(ctx context.Context, digest string, why error, download func() error) error {
	if p.Reporter == nil || !errors.Is(why, ErrMismatch) || ctx.Err() != nil {
		return download()
	}

	report := faults.Report{
		Fault: workloadfaults.CachedImageDamaged(), Subject: digest, State: faults.Handling,
		Since: time.Now(), Tries: 1, LastError: why.Error(), Source: "vmimage.cache",
	}
	p.Reporter.Report(ctx, report)

	err := download()

	report.State = faults.Ended
	if err != nil {
		report.State = faults.Unresolved
	}

	p.Reporter.Report(ctx, report)

	return err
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

		// To start again here would lose the bytes that are there.
		if registryhttp.Unreachable(ctx, err) {
			return nil, 0, errors.Join(err, body.Close())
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
