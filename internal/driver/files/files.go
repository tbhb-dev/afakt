// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package files keeps afakt's files: it closes folders to other accounts, clones disk
// images and finds what a sparse one holds, and locks files.
package files

import (
	"errors"
	"fmt"
	"os"
)

// ErrNoClone asks for a copy of the data, because a clone isn't possible here.
var ErrNoClone = errors.New("cloning isn't supported here")

// MakePrivate makes folder and its missing parents, or closes folder to other
// accounts if it exists.
func MakePrivate(folder string) error { return makePrivate(folder) }

// OwnedDir makes folder unless it exists. Its parent must exist. Linux and macOS
// refuse a link, and a folder that another account owns or that others can open.
// Windows refuses a link or a file, and closes the folder as MakePrivate does.
func OwnedDir(folder string) error { return ownedDir(folder) }

// CheckOwnedDir refuses what OwnedDir refuses, and a missing folder. It makes and
// changes nothing. On Windows, it always returns [errors.ErrUnsupported].
func CheckOwnedDir(folder string) error { return checkOwnedDir(folder) }

// Owner returns the ID of the user that a file belongs to, if it's known. It never is
// on Windows, because nothing there asks for it yet.
func Owner(info os.FileInfo) (int, bool) { return owner(info) }

// SocketOwner returns the user ID that owns the Unix socket at path. Any other file,
// also a symbolic link to a socket, gives [os.ErrInvalid]. An unknown owner gives
// [errors.ErrUnsupported].
func SocketOwner(path string) (int, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, wrap("inspect socket", err)
	}

	if info.Mode().Type() != os.ModeSocket {
		return 0, fmt.Errorf("%q isn't a socket: %w", path, os.ErrInvalid)
	}

	user, known := owner(info)
	if !known {
		return 0, wrap("find the owner of the socket", errors.ErrUnsupported)
	}

	return user, nil
}

// NextData returns the first offset at or after offset where file holds data, and
// [io.EOF] when there's none. It can move the file's read and write position.
func NextData(file *os.File, offset int64) (int64, error) { return nextData(file, offset) }

// Used returns the bytes that the file of info takes on its disk, which is less
// than its size when it has holes. Windows doesn't say, so it returns the size there.
func Used(info os.FileInfo) int64 { return used(info) }

// CloneFile makes the new file dest, which shares the storage of source until one
// of them changes. It never replaces a file. Where that isn't possible, it leaves
// none and returns [ErrNoClone].
func CloneFile(source *os.File, dest string) error { return cloneFile(source, dest) }

// MarkSparse lets file have holes, for a system that stores every byte without it.
func MarkSparse(file *os.File) error { return markSparse(file) }

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	return nil
}
