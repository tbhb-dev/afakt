// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

const (
	// Far more than a bundle ever holds.
	maxUnpacked = 1 << 30

	programMode, textMode = 0o755, 0o644
)

var errArchive = errors.New("not an afakt bundle")

type member struct {
	file string
	mode os.FileMode
}

// members is what a bundle holds, all at its top level.
func members() []member {
	suffix := ""
	if runtime.GOOS == windowsOS {
		suffix = ".exe"
	}

	return []member{
		{file: "afakt" + suffix, mode: programMode},
		{file: "afakt-workload" + suffix, mode: programMode},
		{file: "LICENSE", mode: textMode},
	}
}

// unpack writes a bundle into the empty folder. It takes only regular files with
// the expected names, so no path or link can lead elsewhere.
func unpack(archive io.Reader, folder string) error {
	zipped, err := gzip.NewReader(archive)
	if err != nil {
		return errors.Join(errArchive, err)
	}

	// The limit covers the whole stream, with whatever follows the last file.
	stream := &io.LimitedReader{R: zipped, N: maxUnpacked}

	err = extract(tar.NewReader(stream), folder)
	if err != nil {
		return err
	}

	// Reading to the end checks the checksum.
	_, err = io.Copy(io.Discard, stream)
	if err != nil || stream.N == 0 {
		return errors.Join(fmt.Errorf("%w: it's cut off or too large", errArchive), err)
	}

	return syncFolder(folder)
}

// extract writes each member of the bundle once.
func extract(reader *tar.Reader, folder string) error {
	wanted := members()

	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) && len(wanted) == 0 {
			return nil
		}

		if err != nil {
			return errors.Join(errArchive, err)
		}

		index := slices.IndexFunc(wanted, func(m member) bool { return m.file == header.Name })
		// Only the packer's format, which has no sparse files: they unpack to more
		// than their part of the stream.
		if index < 0 || header.Typeflag != tar.TypeReg || header.Format != tar.FormatUSTAR {
			return fmt.Errorf("%w: unexpected entry %q", errArchive, header.Name)
		}

		err = write(filepath.Join(folder, wanted[index].file), wanted[index].mode, reader)
		if err != nil {
			return err
		}

		wanted = slices.Delete(wanted, index, index+1)
	}
}

// write makes a new file that is on the disk when it returns.
func write(path string, mode os.FileMode, content io.Reader) error {
	//nolint:gosec // The name is one of the bundle's own.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("unpack: %w", err)
	}

	_, err = io.Copy(file, content)
	// The umask may have taken bits away.
	err = errors.Join(err, file.Chmod(mode), file.Sync(), file.Close())
	if err != nil {
		return fmt.Errorf("unpack %s: %w", path, err)
	}

	return nil
}

// repair moves the files that differ from staging into folder. Each rename makes
// a new file, so a running program keeps the old one, and macOS checks the new
// one's signature afresh.
func repair(staging, folder string) error {
	for _, member := range members() {
		fresh, installed := filepath.Join(staging, member.file), filepath.Join(folder, member.file)
		if same(fresh, installed) {
			continue
		}

		err := os.Rename(fresh, installed)
		if err != nil {
			return fmt.Errorf("repair: %w", err)
		}
	}

	return syncFolder(folder)
}

// same reports whether installed is a regular file like fresh. Anything that
// can't be read counts as different, so that it gets replaced.
func same(fresh, installed string) bool {
	want, wantErr := os.Lstat(fresh)
	got, gotErr := os.Lstat(installed)

	if wantErr != nil || gotErr != nil || got.Mode() != want.Mode() || got.Size() != want.Size() {
		return false
	}

	//nolint:gosec // Its own folders.
	wanted, wantErr := os.ReadFile(fresh)
	found, gotErr := os.ReadFile(installed) //nolint:gosec // Its own folder.

	return wantErr == nil && gotErr == nil && bytes.Equal(wanted, found)
}

// syncFolder puts a folder's entries on the disk. Windows can't flush a folder
// through this handle, and NTFS journals its entries.
func syncFolder(folder string) error {
	if runtime.GOOS == windowsOS {
		return nil
	}

	file, err := os.Open(folder) //nolint:gosec // The installation's own folder.
	if err == nil {
		err = errors.Join(file.Sync(), file.Close())
	}

	if err != nil {
		return fmt.Errorf("sync %s: %w", folder, err)
	}

	return nil
}
