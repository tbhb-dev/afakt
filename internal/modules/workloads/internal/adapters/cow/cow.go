// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package cow makes private copies of disk images, and tells whether one is empty.
// A clone uses the same storage as its source until one of them changes. Without a
// clone, the copy has the source's size and gets the parts that hold data. That
// takes little room on Linux and macOS, where the rest are holes. On Windows, the
// copy takes all of its size, because HCS attaches no disk with holes.
package cow

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const (
	private = 0o600
	block   = 1 << 20
)

// Clone copies the file at source to the new file dest. It never replaces a file,
// and a failed call creates none.
func Clone(ctx context.Context, source, dest string) error {
	disk, err := os.Open(source) //nolint:gosec // The caller's own path.
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}

	defer func() { _ = disk.Close() }()

	return CloneFile(ctx, disk, dest)
}

// CloneFile does what [Clone] does, from a file that's open. So a caller can check
// the file first and know that it copies the same one. A clone on macOS keeps the
// mode of source. Every other copy is readable and writable by its owner only.
func CloneFile(ctx context.Context, source *os.File, dest string) error {
	err := files.CloneFile(source, dest)
	if errors.Is(err, files.ErrNoClone) {
		err = duplicate(ctx, source, dest)
	}

	if err != nil {
		return fmt.Errorf("clone %s: %w", source.Name(), err)
	}

	return nil
}

// duplicate writes the data of source to dest, and skips what source never wrote.
func duplicate(ctx context.Context, source *os.File, dest string) (err error) {
	//nolint:gosec // The caller's own path.
	target, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, private)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { err = finish(target, err) }()

	info, err := source.Stat()
	if err != nil {
		return errors.Join(err)
	}

	err = target.Truncate(info.Size())
	if err != nil {
		return errors.Join(err)
	}

	return copyData(ctx, source, target)
}

// finish closes target, and removes it if it's incomplete or didn't close.
func finish(target *os.File, err error) error {
	err = errors.Join(err, target.Close())
	if err != nil {
		_ = os.Remove(target.Name())
	}

	return err
}

func copyData(ctx context.Context, source, target *os.File) error {
	buffer := make([]byte, block)

	for offset := int64(0); ; {
		next, err := files.NextData(source, offset)
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return errors.Join(err)
		}

		count, err := source.ReadAt(buffer, next)
		if err != nil && !errors.Is(err, io.EOF) {
			return errors.Join(err)
		}

		if count == 0 {
			return nil
		}

		_, err = target.WriteAt(buffer[:count], next)
		if err != nil {
			return errors.Join(err)
		}

		offset = next + int64(count)

		if ctx.Err() != nil {
			return errors.Join(ctx.Err())
		}
	}
}

// Blank reports whether file reads as zeros. It reads only the data, because a
// hole reads as zeros, and a disk that was grown can be nearly all holes.
func Blank(file *os.File) (bool, error) {
	buffer, zeros := make([]byte, block), make([]byte, block)

	for offset := int64(0); ; {
		next, err := files.NextData(file, offset)
		if errors.Is(err, io.EOF) {
			return true, nil
		}

		if err != nil {
			return false, errors.Join(err)
		}

		count, err := file.ReadAt(buffer, next)
		if !bytes.Equal(buffer[:count], zeros[:count]) {
			return false, nil
		}

		if errors.Is(err, io.EOF) {
			return true, nil
		}

		if err != nil {
			return false, errors.Join(err)
		}

		offset = next + int64(count)
	}
}
