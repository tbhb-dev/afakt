// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmfiles

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	scanChunk = 1 << 20  // 1 MiB read buffer when scanning for zero ranges.
	zeroUnit  = 64 << 10 // 64 KiB block checked for zeros (NTFS/ReFS sparse unit).
	rangeSize = 16       // Size of Windows FILE_ZERO_DATA_INFORMATION.
)

// Host is the shape that this system's hypervisor takes.
func Host() Shape { return FixedVHD }

// check refuses a file that Windows doesn't attach as a disk. A new file takes
// over the compression and the encryption of its folder.
func check(path string) error {
	const refused = windows.FILE_ATTRIBUTE_SPARSE_FILE | windows.FILE_ATTRIBUTE_COMPRESSED |
		windows.FILE_ATTRIBUTE_ENCRYPTED

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("check a file for the VM: %w", err)
	}

	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || data.FileAttributes&refused != 0 {
		return fmt.Errorf("%s is sparse, compressed or encrypted, and Windows attaches no such "+
			"disk: turn off compression and encryption for its folder: %w", path, os.ErrInvalid)
	}

	return nil
}

// materialize replaces a sparse writable disk with an ordinary copy in place,
// so Hyper-V can attach it. Compressed or encrypted files are left for check.
func materialize(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}

	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || data.FileAttributes&windows.FILE_ATTRIBUTE_SPARSE_FILE == 0 ||
		data.FileAttributes&(windows.FILE_ATTRIBUTE_COMPRESSED|windows.FILE_ATTRIBUTE_ENCRYPTED) != 0 {
		return nil
	}

	temp := path + ".plain"
	_ = os.Remove(temp)

	err = copyWhole(path, temp)
	if err == nil {
		err = os.Rename(temp, path)
	}

	if err != nil {
		_ = os.Remove(temp)

		return fmt.Errorf("materialize %s: %w", path, err)
	}

	return nil
}

// release marks the raw disk at path sparse and deallocates its zero ranges.
// The open shares no writing, so Windows refuses it while Hyper-V or anything else
// may write to the disk. A disk that still ends in a VHD footer is refused too.
func release(ctx context.Context, path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return errors.Join(err)
	}

	// [os.OpenFile] would share writing.
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("open %s to release space: %w", path, err)
	}

	file := os.NewFile(uintptr(handle), path)

	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}

	if hasFooter(info.Size()) {
		return fmt.Errorf("%s still has a VHD footer: %w", path, os.ErrInvalid)
	}

	if info.Size() == 0 {
		return nil
	}

	flag, returned := byte(1), uint32(0)

	err = windows.DeviceIoControl(windows.Handle(file.Fd()), windows.FSCTL_SET_SPARSE,
		&flag, 1, nil, 0, &returned, nil)
	if err == nil {
		err = zeroFile(ctx, file, info.Size())
	}

	if err != nil {
		return fmt.Errorf("release space in %s: %w", path, err)
	}

	return nil
}

func zeroFile(ctx context.Context, file *os.File, size int64) error {
	// Heap-allocated zeroBuf meets ReFS 8-byte alignment requirements for FSCTLs.
	buf, zeros, zeroBuf := make([]byte, scanChunk), make([]byte, zeroUnit), make([]byte, rangeSize)
	zeroStart, offset := int64(-1), int64(0)

	flushZero := func(beyond int64) error {
		if zeroStart < 0 {
			return nil
		}

		_, err := binary.Encode(zeroBuf, binary.LittleEndian, [2]int64{zeroStart, beyond})
		zeroStart = -1

		if err != nil {
			return errors.Join(err)
		}

		var returned uint32

		return errors.Join(windows.DeviceIoControl(windows.Handle(file.Fd()),
			windows.FSCTL_SET_ZERO_DATA, &zeroBuf[0], rangeSize, nil, 0, &returned, nil))
	}

	for offset < size && ctx.Err() == nil {
		readLen, err := file.ReadAt(buf[:min(int64(len(buf)), size-offset)], offset)
		if err != nil && !errors.Is(err, io.EOF) {
			return errors.Join(err)
		}

		if readLen == 0 {
			break
		}

		for pos := 0; pos < readLen; pos += zeroUnit {
			step := min(len(zeros), readLen-pos)
			if !bytes.Equal(buf[pos:pos+step], zeros[:step]) {
				zeroErr := flushZero(offset + int64(pos))
				if zeroErr != nil {
					return zeroErr
				}
			} else if zeroStart < 0 {
				zeroStart = offset + int64(pos)
			}
		}

		offset += int64(readLen)
	}

	return errors.Join(flushZero(offset), ctx.Err())
}
