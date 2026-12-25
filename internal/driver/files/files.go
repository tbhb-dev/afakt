// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package files describes how a host system keeps afakt's files. The package host
// picks the driver of the system that a program is built for.
package files

import (
	"errors"
	"os"
)

// ErrNoClone asks for a copy of the data, because a clone isn't possible here.
var ErrNoClone = errors.New("cloning isn't supported here")

// FS is what each system's driver offers.
type FS interface {
	Private
	Disks
}

// Private keeps folders closed to other accounts.
type Private interface {
	// MakePrivate makes folder and its missing parents, or closes folder to other
	// accounts if it exists.
	MakePrivate(folder string) error
	// OwnedDir makes folder unless it exists. Its parent must exist. Linux and macOS
	// refuse a link, and a folder that another account owns or that others can open.
	// Windows refuses a link or a file, and closes the folder as MakePrivate does.
	OwnedDir(folder string) error
	// CheckOwnedDir refuses what OwnedDir refuses, and a missing folder. It makes and
	// changes nothing. On Windows, it always returns [errors.ErrUnsupported].
	CheckOwnedDir(folder string) error
}

// Disks clones disk images, and finds what a sparse one holds.
type Disks interface {
	// NextData returns the first offset at or after offset where file holds data, and
	// [io.EOF] when there's none. It can move the file's read and write position.
	NextData(file *os.File, offset int64) (int64, error)
	// Used returns the bytes that the file of info takes on its disk, which is less
	// than its size when it has holes. Windows doesn't say, so it returns the size there.
	Used(info os.FileInfo) int64
	// CloneFile makes the new file dest, which shares the storage of source until one
	// of them changes. It never replaces a file. Where that isn't possible, it leaves
	// none and returns [ErrNoClone].
	CloneFile(source *os.File, dest string) error
	// MarkSparse lets file have holes, for a system that stores every byte without it.
	MarkSparse(file *os.File) error
}
