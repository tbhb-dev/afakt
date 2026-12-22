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
	"os"
	"path/filepath"
	"syscall"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

const lockPause = 100 * time.Millisecond

var (
	errMismatch = errors.New("the content doesn't match its digest")
	errShort    = errors.New("the connection closed early")
)

// place puts the verified content of desc at dest, from the cache or else from
// the registry. A damaged cache entry is fetched again.
func (p *pull) place(
	ctx context.Context, desc ocispec.Descriptor, manifest bool, dest string,
) error {
	entry := filepath.Join(p.Cache, "blobs/sha256", desc.Digest.Encoded())
	if link(entry, dest, desc) == nil {
		p.add(desc.Size)

		return nil
	}

	err := p.download(ctx, desc, manifest, entry)
	if err != nil {
		return fmt.Errorf("%s: %w", desc.Digest, err)
	}

	err = link(entry, dest, desc)
	if err != nil {
		return fmt.Errorf("%s: read the cache: %w", desc.Digest, err)
	}

	return nil
}

// link gives the caller its own name for a cache entry, then verifies what that
// name holds. Entries are only ever replaced, never written in place.
func link(entry, dest string, desc ocispec.Descriptor) error {
	_ = os.Remove(dest)

	err := os.Link(entry, dest)
	if err != nil {
		err = duplicate(entry, dest) // Another file system.
	}

	if err == nil {
		err = verify(dest, desc)
	}

	if err != nil {
		_ = os.Remove(dest)
	}

	return err
}

func duplicate(from, dest string) error {
	//nolint:gosec // Both names are in private folders.
	source, err := os.Open(from)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = source.Close() }()

	//nolint:gosec // Both names are in private folders.
	target, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	_, err = io.Copy(target, source)

	return errors.Join(err, target.Close())
}

func verify(path string, desc ocispec.Descriptor) error {
	//nolint:gosec // A file in a private folder, named by a checked digest.
	file, err := os.Open(path)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = file.Close() }()

	sum := sha256.New()

	size, err := io.Copy(sum, file)
	if err != nil {
		return errors.Join(err)
	}

	if size != desc.Size || "sha256:"+hex.EncodeToString(sum.Sum(nil)) != desc.Digest.String() {
		return errMismatch
	}

	return nil
}

// download fills the cache entry. One caller at a time fetches a digest, into a
// partial file that a later caller resumes. Only verified content gets the
// entry's name.
func (p *pull) download(
	ctx context.Context, desc ocispec.Descriptor, manifest bool, entry string,
) error {
	path := filepath.Join(p.Cache, "partial", desc.Digest.Encoded())

	file, err := p.lock(ctx, path)
	if err != nil {
		return err
	}
	// Closing releases the lock.
	defer func() { _ = file.Close() }()

	// Another caller fetched it while this one waited.
	if verify(entry, desc) == nil {
		p.add(desc.Size)

		return errors.Join(os.Remove(path))
	}

	resumed, err := p.fill(ctx, desc, manifest, file)
	// The bytes that an earlier caller left may be the damaged ones.
	if resumed && errors.Is(err, errMismatch) {
		err = file.Truncate(0)
		if err == nil {
			_, err = p.fill(ctx, desc, manifest, file)
		}
	}

	if errors.Is(err, errMismatch) {
		return errors.Join(err, os.Remove(path))
	}

	if err != nil {
		return err
	}

	return errors.Join(os.Rename(path, entry))
}

// lock opens path and waits until no other fetch holds it.
func (p *pull) lock(ctx context.Context, path string) (*os.File, error) {
	for waited := false; ; {
		file, err := tryLock(path)
		if file != nil || err != nil {
			return file, err
		}

		if !waited {
			waited = true

			p.say("Waiting for another fetch of " + p.name)
		}

		select {
		case <-ctx.Done():
			return nil, errors.Join(ctx.Err())
		case <-time.After(lockPause):
		}
	}
}

// tryLock returns neither a file nor an error while another fetch holds path.
func tryLock(path string) (*os.File, error) {
	//nolint:gosec // Named by a checked digest in the private cache.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, privateFile)
	if err != nil {
		return nil, errors.Join(err)
	}

	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		// The last holder may have renamed or removed the file.
		held, heldErr := file.Stat()
		named, namedErr := os.Stat(path)

		if heldErr == nil && namedErr == nil && os.SameFile(held, named) {
			return file, nil
		}
	}

	_ = file.Close()

	if err != nil && !errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, errors.Join(err)
	}

	return nil, nil //nolint:nilnil // Neither means: try again.
}

// fill completes file and verifies it. It reports whether it kept bytes that
// were already there.
func (p *pull) fill(
	ctx context.Context, desc ocispec.Descriptor, manifest bool, file *os.File,
) (bool, error) {
	info, err := file.Stat()
	if err != nil {
		return false, errors.Join(err)
	}

	have := info.Size()
	if have > desc.Size {
		have = 0
	}

	// Every byte is already there.
	if have == desc.Size && have > 0 {
		p.add(have)

		return true, verify(file.Name(), desc)
	}

	resumed, err := p.receive(ctx, desc, manifest, file, have)
	if err != nil {
		return resumed, err
	}

	return resumed, verify(file.Name(), desc)
}

// receive appends the content of desc to the first have bytes of file.
func (p *pull) receive(
	ctx context.Context, desc ocispec.Descriptor, manifest bool, file *os.File, have int64,
) (bool, error) {
	body, start, err := p.body(ctx, desc, manifest, have)
	if err != nil {
		return false, classify(ctx, err)
	}
	defer func() { _ = body.Close() }()

	resumed := start > 0

	err = errors.Join(file.Truncate(start))
	if err == nil {
		_, err = file.Seek(start, io.SeekStart)
	}

	if err != nil {
		return resumed, errors.Join(err)
	}

	p.add(start)

	// One byte more than declared shows that the content is too long.
	count, err := io.Copy(io.MultiWriter(file, &p.meter), io.LimitReader(body, desc.Size-start+1))
	if err != nil {
		return resumed, classify(ctx, err)
	}

	if start+count < desc.Size {
		return resumed, errShort
	}

	return resumed, nil
}

// body opens the content of desc, from offset when the registry can do that.
func (p *pull) body(
	ctx context.Context, desc ocispec.Descriptor, manifest bool, offset int64,
) (io.ReadCloser, int64, error) {
	store := p.repo.Blobs()

	open := store.Fetch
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
