// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package programs says where the installed programs of one user live on a host
// system, and moves the links that choose a version of them. Each system has its
// driver in a file of its own, and [New] returns the one of the present system.
//
// It also says where a vendor's program is, such as claude, and what environment
// lets one run with a folder of its own as its user's.
package programs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var (
	// ErrNoHome reports an environment that names no absolute home folder.
	ErrNoHome = errors.New("no absolute home folder")
	// ErrNotLink reports something else in the place of a link.
	ErrNotLink = errors.New("not a link")
)

// Lookup reads an environment variable, as [os.LookupEnv] does.
type Lookup func(string) (string, bool)

// Folders are absolute.
type Folders struct {
	// Root holds the versions, the links to them and the state of afaktup. It's
	// apart from afakt's data, which people delete to start again.
	Root string
	// Commands is the folder for the names that a person types.
	Commands string
}

// Driver is what differs between the host systems.
type Driver interface {
	// Folders returns [ErrNoHome] if the environment names no home folder.
	Folders(lookup Lookup) (Folders, error)
	// Platform names the system and its processor as a release does, such as
	// darwin_arm64.
	Platform() string
	// Executable returns the file name of a program.
	Executable(name string) string
	// Point makes link lead to target, in a folder where only one caller writes.
	// The link is there at every moment, with the old target or the new one. If
	// something other than a link is in the way, it stays, and Point returns
	// [ErrNotLink].
	Point(link, target string) error
	// IsLink returns false if nothing has the name, and [ErrNotLink] if something
	// has it that Point wouldn't move.
	IsLink(name string) (bool, error)
	// LocksHoldFolders reports whether a folder refuses a rename while a locked
	// file in it is open.
	LocksHoldFolders() bool
	// Explain adds the way out to err if the system refused to follow a link that
	// Point made. Other errors, and nil, come back as they are.
	Explain(err error) error
	// Sync puts the names in folder on the disk.
	Sync(folder string) error
}

// Point is [Driver.Point] for systems with symbolic links. It makes the new link
// beside the old one, with .next at the end of its name.
func Point(link, target string) error {
	next := link + ".next"

	_, err := IsLink(link)
	if err != nil {
		return err
	}

	// A run that stopped between the two steps left this one.
	leftover, err := IsLink(next)
	if err != nil {
		return err
	}

	if leftover {
		err = os.Remove(next)
	}

	if err == nil {
		err = os.Symlink(target, next)
	}

	if err == nil {
		err = os.Rename(next, link)
	}

	if err != nil {
		return fmt.Errorf("point %q at %q: %w", link, target, err)
	}

	return Sync(filepath.Dir(link))
}

// IsLink is [Driver.IsLink] for systems with symbolic links.
func IsLink(name string) (bool, error) {
	info, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("inspect link: %w", err)
	}

	if info.Mode().Type() != os.ModeSymlink {
		return false, fmt.Errorf("%q: %w", name, ErrNotLink)
	}

	return true, nil
}

// Sync is [Driver.Sync] for systems that can flush a folder.
func Sync(folder string) error {
	dir, err := os.Open(folder) //nolint:gosec // The caller chose its own folder.
	if err == nil {
		err = errors.Join(dir.Sync(), dir.Close())
	}

	if err != nil {
		return fmt.Errorf("sync folder: %w", err)
	}

	return nil
}
