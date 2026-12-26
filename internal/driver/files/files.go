// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package files describes how a host system keeps afakt's files. The package host
// picks the driver of the system that a program is built for.
package files

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

// ErrLocked reports a lock that someone else holds.
var ErrLocked = errors.New("the file is locked")

// Mode says whether a lock admits other holders.
type Mode int

// [Shared] locks coexist. An [Exclusive] lock is alone.
const (
	Shared Mode = iota
	Exclusive
)

// ErrNoClone asks for a copy of the data, because a clone isn't possible here.
var ErrNoClone = errors.New("cloning isn't supported here")

// FS is what each system's driver offers.
type FS interface {
	Private
	Disks
	Locks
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

// Locks locks files, and passes the locks to child processes. Both methods return
// [os.ErrNotExist] when there's no file to lock.
type Locks interface {
	// TryLock takes the lock on the file at path without waiting. It returns
	// [ErrLocked] when someone else holds it.
	TryLock(path string, mode Mode) (Lock, error)
	// WaitLock waits until it has the lock on the file at path, or until ctx ends.
	// When ctx ends first, it returns that error and holds nothing.
	WaitLock(ctx context.Context, path string, mode Mode) (Lock, error)
}

// Lock is a lock in hand. It ends when every process that holds it has let go.
type Lock interface {
	// Unlock releases the lock at once. On Linux and macOS, it also does so for any
	// process that has a copy of it. So after ShareWith, use Close to leave the child
	// its lock.
	Unlock() error
	// Close closes this process's copy of the lock, for use after handing it to a
	// child. A forked process keeps a copy until it runs its program, so call Unlock
	// when the lock has to be free on return.
	Close() error
	// ShareWith passes the lock to command, which then holds it for as long as it
	// runs. Call it before command starts.
	ShareWith(command *exec.Cmd)
	// Stat describes the locked file, wherever its path leads by now.
	Stat() (os.FileInfo, error)
}
