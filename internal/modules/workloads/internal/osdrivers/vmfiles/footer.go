// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmfiles

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	sectorSize = 512
	// blockSize divides the size of every raw disk: each is a file system of
	// blocks of this size. So a file with one sector more ends in a footer.
	blockSize = 4096
)

// hasFooter says whether a disk's file of size bytes ends in a footer. Only the
// size says it. A guest writes its disk's last sector, and could put a footer
// there that Windows would read, but it can't change the size.
func hasFooter(size int64) bool { return size%blockSize == sectorSize }

// cut takes the footer off the disk at path, if it has one.
func cut(path string) error {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil || !hasFooter(info.Size()) {
		return errors.Join(err)
	}

	return errors.Join(os.Truncate(path, info.Size()-sectorSize))
}

// addFooter turns the disk at path into a fixed VHD, by adding one sector that
// the guest doesn't see. A footer that's there already goes first.
func addFooter(path string) error {
	err := cut(path)
	if err != nil {
		return err
	}

	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY, 0)
	if err != nil {
		return errors.Join(err)
	}

	info, err := file.Stat()
	if err == nil && (info.Size() == 0 || info.Size()%blockSize != 0) {
		err = fmt.Errorf("%s has %d bytes, not whole blocks: %w", path, info.Size(), os.ErrInvalid)
	}

	if err == nil {
		_, err = file.WriteAt(footer(info.Size()), info.Size())
	}

	return errors.Join(err, file.Close())
}

// footer is the last sector of a fixed VHD, from Microsoft's "Virtual Hard Disk
// Image Format Specification". The numbers in the calls are its offsets.
//
//nolint:gosec,mnd // Offsets and fixed values of the format, and a positive size.
func footer(size int64) []byte {
	sector := make([]byte, sectorSize)
	order := binary.BigEndian

	copy(sector, "conectix")
	order.PutUint32(sector[8:], 2)           // Features: always set.
	order.PutUint32(sector[12:], 0x10000)    // Version 1.0.
	order.PutUint64(sector[16:], ^uint64(0)) // A fixed disk has no table.
	copy(sector[28:], "afkt")
	copy(sector[36:], "Wi2k")
	order.PutUint64(sector[40:], uint64(size))
	order.PutUint64(sector[48:], uint64(size))

	// Windows reads the size above. Older programs read the geometry.
	cylinders := min(size/sectorSize/16/63, 0xffff)
	order.PutUint16(sector[56:], uint16(cylinders))
	sector[58], sector[59] = 16, 63
	order.PutUint32(sector[60:], 2) // Fixed.

	// The disk's identity. Read never fails.
	_, _ = rand.Read(sector[68:84])

	sum := uint32(0)
	for _, value := range sector {
		sum += uint32(value)
	}

	order.PutUint32(sector[64:], ^sum)

	return sector
}
