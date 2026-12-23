// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package hcs

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	footerSize   = 512
	footerCookie = "conectix"
	privateDir   = 0o700
)

// diskName matches the names that Cloud Hypervisor's driver takes. A name becomes
// a file name and a part of the kernel's command line.
var diskName = regexp.MustCompile("^[a-z0-9-]{1,14}$")

func checkNames(disks []workload.Disk) error {
	for _, disk := range disks {
		if !diskName.MatchString(disk.Name) {
			return fmt.Errorf("disk name %q: %w", disk.Name, os.ErrInvalid)
		}
	}

	return nil
}

// layOut gives each disk a second name that ends in .vhd, and a footer. A fixed
// VHD is a raw disk with one more sector, so nothing is copied. It empties folder
// first. When it fails, it takes back the folder, the names and the footers that
// it made, and leaves machine as it was.
func layOut(folder string, machine *workload.Machine) error {
	err := checkNames(machine.Disks)
	if err != nil {
		return err
	}

	err = os.RemoveAll(folder) // What a killed supervisor left.
	if err == nil {
		err = os.Mkdir(folder, privateDir)
	}

	if err != nil {
		return err //nolint:wrapcheck // It names the path.
	}

	disks := slices.Clone(machine.Disks)
	undos := make([]func() error, 0, len(disks))

	for lun, disk := range disks {
		name := filepath.Join(folder, disk.Name+".vhd")

		undo, err := prepare(disk.Path, name)
		if err != nil {
			failures := []error{fmt.Errorf("prepare the disk %s: %w", disk.Name, err)}

			for _, undo := range slices.Backward(undos) {
				failures = append(failures, undo())
			}

			// Remove, unlike RemoveAll, keeps what someone else put there.
			return errors.Join(append(failures, os.Remove(folder))...)
		}

		undos = append(undos, undo)
		disks[lun].Path = name
	}

	machine.Disks = disks

	return nil
}

// prepare links the disk at path as name and adds its footer. undo takes both
// back. When it fails, it has already done so.
func prepare(path, name string) (func() error, error) {
	err := os.Link(path, name)
	if err != nil {
		return nil, err //nolint:wrapcheck // It names the paths.
	}

	size, grew, err := addFooter(name)
	undo := func() error {
		var err error
		if grew {
			err = os.Truncate(name, size)
		}

		return errors.Join(err, os.Remove(name))
	}

	if err != nil {
		return nil, errors.Join(err, undo())
	}

	return undo, nil
}

// addFooter turns a raw disk into a fixed VHD. A disk that is one stays as it is.
// It returns the size that the file had, and whether it wrote past that, whole or
// not.
func addFooter(path string) (int64, bool, error) {
	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, 0)
	if err != nil {
		return 0, false, err //nolint:wrapcheck // It names the path.
	}

	size, grew, err := grow(file)

	return size, grew, errors.Join(err, file.Close())
}

// grow is addFooter on the open file.
func grow(file *os.File) (int64, bool, error) {
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, false, err //nolint:wrapcheck // It names the path.
	}

	if size >= footerSize {
		cookie := make([]byte, len(footerCookie))

		_, err = file.ReadAt(cookie, size-footerSize)
		if err != nil || string(cookie) == footerCookie {
			return size, false, err //nolint:wrapcheck // It names the path.
		}
	}

	if size == 0 || size%footerSize != 0 {
		err = fmt.Errorf("its size is %d bytes, not whole sectors: %w", size, os.ErrInvalid)

		return size, false, err
	}

	_, err = file.WriteAt(footer(size), size)

	return size, true, err //nolint:wrapcheck // It names the path.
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

	// The disk's identity. Read never fails.
	_, _ = rand.Read(sector[68:84])

	sum := uint32(0)
	for _, value := range sector {
		sum += uint32(value)
	}

	order.PutUint32(sector[64:], ^sum)

	return sector
}
