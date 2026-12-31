// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs

import (
	"path/filepath"
	"runtime"
)

var _ Driver = Linux{}

// Linux finds and links the programs of one user.
type Linux struct{}

// New returns the driver of this system.
func New() Linux { return Linux{} }

// Folders follows the XDG base directories. They have no variable for commands.
func (Linux) Folders(lookup Lookup) (Folders, error) {
	home, _ := lookup("HOME")
	if !filepath.IsAbs(home) {
		return Folders{}, ErrNoHome
	}

	data, _ := lookup("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}

	return Folders{
		Root:     filepath.Join(data, "afaktup"),
		Commands: filepath.Join(home, ".local", "bin"),
	}, nil
}

// Platform returns the name of this system in a release.
func (Linux) Platform() string { return "linux_" + runtime.GOARCH }

// Executable returns name, because programs have no suffix here.
func (Linux) Executable(name string) string { return name }

// Point moves a symbolic link.
func (Linux) Point(link, target string) error {
	return Point(link, target)
}

// IsLink accepts a symbolic link.
func (Linux) IsLink(name string) (bool, error) {
	return IsLink(name)
}

// LocksHoldFolders returns false, because a folder with an open file moves here.
func (Linux) LocksHoldFolders() bool { return false }

// Explain returns err, because this system follows each symbolic link.
func (Linux) Explain(err error) error { return err }

// Sync flushes a folder.
func (Linux) Sync(folder string) error {
	return Sync(folder)
}
