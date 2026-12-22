// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

// Package vmimage keeps the content of VM and workload images in a cache that
// names every entry by its digest.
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
)

const (
	privateFile = 0o600
	privateDir  = 0o700
	lockPause   = 100 * time.Millisecond
)

var (
	// ErrMismatch means that content doesn't match its digest.
	ErrMismatch = errors.New("the content doesn't match its digest")
	// ErrShort means that a transfer ended before all of the content arrived.
	ErrShort = errors.New("the transfer ended early")

	errBlob = errors.New("invalid digest or size")

	validDigest = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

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

// Cache is a folder of blobs that every image shares. Its entries are only ever
// replaced, never written in place.
type Cache struct{ Dir string }

// Place puts the verified content of blob at dest, from the cache or else from
// source. It fetches a damaged entry again. dest can share its storage with the
// entry, so don't write it in place. The caller limits blob.Size, and keeps
// credentials out of the errors that source returns.
func (c Cache) Place(ctx context.Context, blob Blob, dest string, source Source) error {
	// The digest names files, so check it before any path is built.
	if !validDigest.MatchString(blob.Digest) || blob.Size < 0 {
		return errBlob
	}

	name := blob.Digest[len("sha256:"):]
	entry := filepath.Join(c.Dir, "blobs", name)

	if link(entry, dest, blob) == nil {
		return nil
	}

	partial := filepath.Join(c.Dir, "partial", name)

	err := errors.Join(os.MkdirAll(filepath.Dir(entry), privateDir),
		os.MkdirAll(filepath.Dir(partial), privateDir))
	if err == nil {
		err = download(ctx, blob, partial, entry, source)
	}

	if err == nil {
		err = link(entry, dest, blob)
	}

	if err != nil {
		return fmt.Errorf("%s: %w", blob.Digest, err)
	}

	return nil
}

// link gives the caller its own name for an entry, then verifies what that name
// holds.
func link(entry, dest string, blob Blob) error {
	_ = os.Remove(dest)

	// macOS follows a symbolic link when it makes a hard link, so look first.
	info, err := os.Lstat(entry)
	if err != nil || !info.Mode().IsRegular() {
		return errors.Join(err, ErrMismatch)
	}

	err = os.Link(entry, dest)
	if err != nil {
		err = duplicate(entry, dest) // Another file system.
	}

	if err == nil {
		err = verify(dest, blob)
	}

	if err != nil {
		_ = os.Remove(dest)
	}

	return err
}

func duplicate(entry, dest string) error {
	//nolint:gosec // An entry of the private cache.
	source, err := os.Open(entry)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = source.Close() }()

	//nolint:gosec // The caller's own path.
	target, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	_, err = io.Copy(target, source)

	return errors.Join(err, target.Close())
}

func verify(path string, blob Blob) error {
	// Don't follow a link, or wait for the writer of a pipe.
	//nolint:gosec // A cache file, or the caller's link to one.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.Join(err, ErrMismatch)
	}

	sum := sha256.New()

	size, err := io.Copy(sum, file)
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
	if verify(entry, blob) == nil {
		return errors.Join(os.Remove(partial))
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
		return true, verify(file.Name(), blob)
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
	count, err := io.Copy(file, io.LimitReader(body, blob.Size-start+1))
	if err != nil {
		return resumed, errors.Join(err)
	}

	if start+count < blob.Size {
		return resumed, ErrShort
	}

	return resumed, verify(file.Name(), blob)
}
