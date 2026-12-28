// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	sectorSize   = 512
	footerCookie = "conectix"
)

// AddFooter turns the raw disk at path into the fixed VHD that [Driver] takes,
// by adding one sector. The guest doesn't see that sector. A disk that already
// ends in its footer stays as it is. The file's name has to end in .vhd.
func AddFooter(path string) error {
	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("add a disk's footer: %w", err)
	}

	return errors.Join(grow(file), file.Close())
}

// grow is AddFooter on the open file.
func grow(file *os.File) error {
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return fmt.Errorf("measure a disk: %w", err)
	}

	if size == 0 || size%sectorSize != 0 {
		err = fmt.Errorf("its size is %d bytes, not whole sectors: %w", size, os.ErrInvalid)

		return fmt.Errorf("%s: %w", file.Name(), err)
	}

	last := make([]byte, sectorSize)

	_, err = file.ReadAt(last, size-sectorSize)
	if err != nil {
		return fmt.Errorf("read a disk's end: %w", err)
	}

	// A footer says how much of the file comes before it.
	if string(last[:len(footerCookie)]) == footerCookie &&
		binary.BigEndian.Uint64(last[48:])+sectorSize == uint64(size) { //nolint:gosec // Positive.
		return nil
	}

	_, err = file.WriteAt(footer(size), size)
	if err != nil {
		return fmt.Errorf("write a disk's footer: %w", err)
	}

	return nil
}

// footer is the last sector of a fixed VHD, from Microsoft's "Virtual Hard Disk
// Image Format Specification". The numbers in the calls are its offsets.
//
//nolint:gosec,mnd // Offsets and fixed values of the format, and a positive size.
func footer(size int64) []byte {
	sector := make([]byte, sectorSize)
	order := binary.BigEndian

	copy(sector, footerCookie)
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
