// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
	"go.tbhb.dev/afakt/internal/support/program"
)

var (
	errVersion = errors.New("not the name of a version")

	// versionName is safe as the name of a folder. Windows drops a dot at the end.
	versionName = regexp.MustCompile(`^v[0-9A-Za-z.+_-]{0,98}[0-9A-Za-z_-]$`)
)

// Add installs a verified bundle as version, complete or not at all. If version is
// installed, it restores what's missing or changed, and leaves the other files
// alone. After an error, call it again with the same bundle.
func (i Installation) Add(ctx context.Context, version string, archive io.Reader) error {
	if !versionName.MatchString(version) {
		return fmt.Errorf("%q: %w", version, errVersion)
	}

	fresh := filepath.Join(i.Root, program.Staging, "unpacked")

	// The bundle may be in the same staging folder, so the rest of it stays.
	err := errors.Join(host.New().MakePrivate(filepath.Join(i.Root, program.Versions)),
		host.New().MakePrivate(filepath.Dir(fresh)), os.RemoveAll(fresh))
	if err == nil {
		// If this fails, the next call tries again and reports it.
		defer func() { _ = os.RemoveAll(fresh) }()

		err = Unpack(archive, fresh)
	}

	if err == nil {
		err = i.place(ctx, fresh, version)
	}

	if err != nil {
		return fmt.Errorf("add %s: %w", version, err)
	}

	return nil
}

// place moves the folder fresh to its version, or its files if the version is there.
func (i Installation) place(ctx context.Context, fresh, version string) error {
	folder := i.Folder(version)

	installed, err := i.Has(ctx, version)
	if err != nil {
		return err
	}

	if installed {
		return errors.Join(repair(fresh, folder), i.driver.Sync(folder))
	}

	err = i.driver.Sync(fresh)
	if err == nil {
		err = os.Rename(fresh, folder)
	}

	return errors.Join(err, i.driver.Sync(filepath.Dir(folder)))
}

// repair moves the files that differ from fresh to folder. A program that runs
// keeps its old file, and macOS checks the signature of the new one afresh.
func repair(fresh, folder string) error {
	entries, err := os.ReadDir(fresh)

	for _, entry := range entries {
		from, to := filepath.Join(fresh, entry.Name()), filepath.Join(folder, entry.Name())
		// Running programs hold their lock on the file that's there.
		if err == nil && entry.Name() != program.InUse && !same(from, to) {
			err = os.Rename(from, to)
		}
	}

	if err == nil {
		err = atomicfile.Create(filepath.Join(folder, program.InUse))
	}

	return errors.Join(err)
}

// same reports whether installed is a file like fresh. One that it can't read
// counts as different, so it gets replaced.
func same(fresh, installed string) bool {
	want, wantErr := os.Lstat(fresh)
	got, gotErr := os.Lstat(installed)

	if wantErr != nil || gotErr != nil || got.Mode() != want.Mode() || got.Size() != want.Size() {
		return false
	}

	wanted, wantErr := os.Open(fresh)   //nolint:gosec // In the installation's own folder.
	found, gotErr := os.Open(installed) //nolint:gosec // In the installation's own folder.

	// Closing a file that didn't open does nothing.
	defer func() { _ = errors.Join(wanted.Close(), found.Close()) }()

	return wantErr == nil && gotErr == nil && equal(wanted, found, want.Size())
}

// equal compares two files of this size piece by piece, because a program has more
// than 100 MB.
func equal(one, other io.Reader, size int64) bool {
	const piece = 64 << 10

	left, right := make([]byte, piece), make([]byte, piece)

	for ; size > 0; size -= piece {
		part := min(size, piece)
		_, err := io.ReadFull(one, left[:part])
		_, otherErr := io.ReadFull(other, right[:part])

		if err != nil || otherErr != nil || !bytes.Equal(left[:part], right[:part]) {
			return false
		}
	}

	return true
}
