// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

// Package vmimage fetches VM and workload images from registries into a
// cache that names every entry by its digest.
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
	"regexp"
	"syscall"
	"time"

	"oras.land/oras-go/v2/content"

	"go.tbhb.dev/afakt/internal/adapter/outbound/cow"
	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
)

const (
	entryFile   = 0o400
	privateFile = 0o600
	privateDir  = 0o700
	lockPause   = 100 * time.Millisecond
)

var (
	// ErrMismatch means that content doesn't match its digest.
	ErrMismatch = errors.New("the content doesn't match its digest")
	// ErrShort means that a transfer ended before all of the content arrived.
	ErrShort = errors.New("the transfer ended early")

	errBlob    = errors.New("invalid digest or size")
	errDir     = errors.New("the cache has no folder")
	errPartial = errors.New("the partial file isn't a regular file")

	validDigest = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

	// The errortype analyzer needs this to know how the package uses the type.
	_ error = syscall.Errno(0)
)

// Blob names content by its digest and size.
type Blob struct {
	Digest string // "sha256:" and 64 hexadecimal digits.
	Size   int64
}

// Source opens a blob's content. It starts at offset, or at zero when it can't
// start anywhere else, and reports which. Reading it fails once ctx ends.
type Source func(ctx context.Context, offset int64) (io.ReadCloser, int64, error)

// Cache is a folder of blobs that every image shares. Its entries are read-only,
// and are only ever replaced, never written in place.
type Cache struct{ Dir string }

// Place puts the verified content of blob at dest, from the cache or else from
// source. It fetches a damaged entry again. dest is the caller's own file: it's
// writable, and a write to it changes neither the entry nor another caller's
// file. A failed call leaves dest as it was. The caller limits blob.Size, and
// keeps credentials out of the errors that source returns.
func (c Cache) Place(ctx context.Context, blob Blob, dest string, source Source) error {
	// An empty folder would put the cache in the working directory.
	if c.Dir == "" {
		return errDir
	}

	// The digest names files, so check it before any path is built.
	if !validDigest.MatchString(blob.Digest) || blob.Size < 0 {
		return errBlob
	}

	name := blob.Digest[len("sha256:"):]
	entry := c.entry(blob.Digest)

	if give(ctx, entry, dest, blob) == nil {
		used(entry)

		return nil
	}

	partial := filepath.Join(c.Dir, "partial", name)

	err := errors.Join(ctx.Err(), os.MkdirAll(filepath.Dir(entry), privateDir),
		os.MkdirAll(filepath.Dir(partial), privateDir))
	if err == nil {
		err = download(ctx, blob, partial, entry, source)
	}

	if err == nil {
		err = give(ctx, entry, dest, blob)
	}

	if err != nil {
		return fmt.Errorf("%s: %w", blob.Digest, err)
	}

	used(entry)

	return nil
}

// used marks the entry as used now, for the cleanup, which takes the oldest
// first. A failure only makes the entry go sooner.
func used(entry string) { _ = os.Chtimes(entry, time.Time{}, time.Now()) }

// entry is the file of a checked digest.
func (c Cache) entry(digest string) string {
	return filepath.Join(c.Dir, "blobs", digest[len("sha256:"):])
}

// give replaces dest with the caller's own copy of an entry, once the copy is
// verified.
//
// The check reads the copy, not the entry, so the caller gets the bytes that
// were checked, whatever happens to the entry meanwhile. A clone is as separate
// as a plain copy: a later write to one file doesn't reach the other.
func give(ctx context.Context, entry, dest string, blob Blob) error {
	source, err := openRegular(entry)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()

	// Here, so that it also covers an entry that was left writable.
	err = source.Chmod(entryFile)
	if err != nil {
		return errors.Join(err)
	}

	// The copy gets its name only when it's ready, so build it beside dest.
	folder, err := os.MkdirTemp(filepath.Dir(dest), ".vmimage-*")
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = os.RemoveAll(folder) }()

	staged := filepath.Join(folder, "blob")
	err = cow.CloneFile(ctx, source, staged)

	// A clone takes the entry's mode.
	if err == nil {
		err = os.Chmod(staged, privateFile)
	}

	if err == nil {
		err = verify(ctx, staged, blob)
	}

	if err == nil {
		err = os.Rename(staged, dest)
	}

	return errors.Join(err)
}

type readFunc func([]byte) (int, error)

func (read readFunc) Read(data []byte) (int, error) { return read(data) }

// untilDone stops reading from source once ctx ends, so that a long hash or copy
// ends with it.
func untilDone(ctx context.Context, source io.Reader) io.Reader {
	return readFunc(func(data []byte) (int, error) {
		err := ctx.Err()
		if err != nil {
			return 0, errors.Join(err)
		}

		return source.Read(data)
	})
}

// openRegular opens a file for reading, and refuses anything else.
func openRegular(path string) (*os.File, error) {
	// Don't follow a link, or wait for the writer of a pipe.
	//nolint:gosec // A cache file, or a copy of one.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.Join(err)
	}

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()

		return nil, errors.Join(err, ErrMismatch)
	}

	return file, nil
}

func verify(ctx context.Context, path string, blob Blob) error {
	file, err := openRegular(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	sum := sha256.New()

	size, err := io.Copy(sum, untilDone(ctx, file))
	if err != nil {
		return errors.Join(err)
	}

	if size != blob.Size || "sha256:"+hex.EncodeToString(sum.Sum(nil)) != blob.Digest {
		return ErrMismatch
	}

	return nil
}

// download fills the entry. One caller at a time fetches a digest, into a
// partial file that a later caller resumes. Only verified content gets the
// entry's name.
func download(ctx context.Context, blob Blob, partial, entry string, source Source) error {
	file, err := lock(ctx, partial)
	if err != nil {
		return err
	}
	// Closing releases the lock.
	defer func() { _ = file.Close() }()

	// Another caller fetched it while this one waited.
	if verify(ctx, entry, blob) == nil {
		return errors.Join(os.Remove(partial))
	}

	// A cancel can end that check, and then the entry may well be good.
	if ctx.Err() != nil {
		return errors.Join(ctx.Err())
	}

	resumed, err := fill(ctx, blob, file, source)
	// The bytes that an earlier caller left may be the damaged ones.
	if resumed && errors.Is(err, ErrMismatch) {
		err = file.Truncate(0)
		if err == nil {
			_, err = fill(ctx, blob, file, source)
		}
	}

	if errors.Is(err, ErrMismatch) {
		return errors.Join(err, os.Remove(partial))
	}

	if err != nil {
		return err
	}

	return errors.Join(os.Rename(partial, entry))
}

// lock opens path and waits until no other caller holds it.
func lock(ctx context.Context, path string) (*os.File, error) {
	for {
		file, err := tryLock(path)
		if file != nil || err != nil {
			return file, err
		}

		select {
		case <-ctx.Done():
			return nil, errors.Join(ctx.Err())
		case <-time.After(lockPause):
		}
	}
}

// tryLock returns neither a file nor an error while another caller holds path.
func tryLock(path string) (*os.File, error) {
	// Don't follow a link to a file outside the cache.
	const flags = os.O_CREATE | os.O_RDWR | syscall.O_NOFOLLOW | syscall.O_NONBLOCK

	//nolint:gosec // Named by a checked digest in the private cache.
	file, err := os.OpenFile(path, flags, privateFile)
	if err != nil {
		return nil, errors.Join(err)
	}

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()

		return nil, errors.Join(err, errPartial)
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
func fill(ctx context.Context, blob Blob, file *os.File, source Source) (bool, error) {
	info, err := file.Stat()
	if err != nil {
		return false, errors.Join(err)
	}

	have := info.Size()
	if have > blob.Size {
		have = 0
	}

	// Every byte is already there.
	if have == blob.Size && have > 0 {
		return true, verify(ctx, file.Name(), blob)
	}

	body, start, err := source(ctx, have)
	if err != nil {
		return false, err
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

	// One byte more than declared shows that the content is too long.
	count, err := io.Copy(file, io.LimitReader(untilDone(ctx, body), blob.Size-start+1))
	if err != nil {
		return resumed, errors.Join(err)
	}

	if start+count < blob.Size {
		return resumed, ErrShort
	}

	return resumed, verify(ctx, file.Name(), blob)
}

// classify maps registry errors to the cache's transfer errors.
func classify(ctx context.Context, err error) error {
	if ctx.Err() == nil && errors.Is(err, ErrCredential) {
		return ErrCredential
	}

	err = registryhttp.Classify(ctx, err)

	switch {
	case errors.Is(err, content.ErrMismatchedDigest):
		return ErrMismatch
	case errors.Is(err, io.ErrUnexpectedEOF):
		return ErrShort
	}

	return errors.Join(err)
}
