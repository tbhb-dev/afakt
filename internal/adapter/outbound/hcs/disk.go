// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package hcs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	footerSize   = 512
	footerCookie = "conectix"
	privateDir   = 0o700
)

// layOut gives each disk a second name that ends in .vhd, and a footer. A fixed
// VHD is a raw disk with one more sector, so nothing is copied.
func layOut(folder string, machine *workload.Machine) error {
	err := os.RemoveAll(folder) // What a killed supervisor left.
	if err == nil {
		err = os.MkdirAll(folder, privateDir)
	}

	if err != nil {
		return err //nolint:wrapcheck // It names the path.
	}

	for lun, disk := range machine.Disks {
		name := filepath.Join(folder, disk.Name+".vhd")

		err = os.Link(disk.Path, name)
		if err == nil {
			err = addFooter(name)
		}

		if err != nil {
			return fmt.Errorf("prepare the disk %s: %w", disk.Name, err)
		}

		machine.Disks[lun].Path = name
	}

	return nil
}

// addFooter turns a raw disk into a fixed VHD. A disk that is one stays as it is.
func addFooter(path string) (err error) {
	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, 0)
	if err != nil {
		return err //nolint:wrapcheck // It names the path.
	}

	defer func() { err = errors.Join(err, file.Close()) }()

	size, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return err //nolint:wrapcheck // It names the path.
	}

	if size >= footerSize {
		cookie := make([]byte, len(footerCookie))

		_, err = file.ReadAt(cookie, size-footerSize)
		if err != nil || string(cookie) == footerCookie {
			return err //nolint:wrapcheck // It names the path.
		}
	}

	if size == 0 || size%footerSize != 0 {
		return fmt.Errorf("its size is %d bytes, not whole sectors: %w", size, os.ErrInvalid)
	}

	_, err = file.WriteAt(footer(size), size)

	return err //nolint:wrapcheck // It names the path.
}

// footer is the last sector of a fixed VHD, from Microsoft's "Virtual Hard Disk
// Image Format Specification". The numbers in the calls are its offsets.
//
//nolint:gosec,mnd // Offsets and fixed values of the format, and a positive size.
func footer(size int64) []byte {
	sector := make([]byte, footerSize)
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
	cylinders := min(size/footerSize/16/63, 0xffff)
	order.PutUint16(sector[56:], uint16(cylinders))
	sector[58], sector[59] = 16, 63
	order.PutUint32(sector[60:], 2) // Fixed.

	// The identity only has to differ between disks that depend on each other.
	order.PutUint64(sector[68:], uint64(size))

	sum := uint32(0)
	for _, value := range sector {
		sum += uint32(value)
	}

	order.PutUint32(sector[64:], ^sum)

	return sector
}
