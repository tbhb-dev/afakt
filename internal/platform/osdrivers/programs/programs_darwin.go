// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs

import (
	"path/filepath"
	"runtime"
)

var _ Driver = MacOS{}

// MacOS finds and links the programs of one user.
type MacOS struct{}

// New returns the driver of this system.
func New() MacOS { return MacOS{} }

// Folders returns folders below the user's home.
func (MacOS) Folders(lookup Lookup) (Folders, error) {
	home, _ := lookup("HOME")
	if !filepath.IsAbs(home) {
		return Folders{}, ErrNoHome
	}

	return Folders{
		Root:     filepath.Join(home, "Library", "Application Support", "dev.afaktup"),
		Commands: filepath.Join(home, ".local", "bin"),
	}, nil
}

// Platform returns the name of this system in a release.
func (MacOS) Platform() string { return "darwin_" + runtime.GOARCH }

// Executable returns name, because programs have no suffix here.
func (MacOS) Executable(name string) string { return name }

// Point moves a symbolic link.
func (MacOS) Point(link, target string) error {
	return Point(link, target)
}

// IsLink accepts a symbolic link.
func (MacOS) IsLink(name string) (bool, error) {
	return IsLink(name)
}

// LocksHoldFolders returns false, because a folder with an open file moves here.
func (MacOS) LocksHoldFolders() bool { return false }

// Explain returns err, because this system follows each symbolic link.
func (MacOS) Explain(err error) error { return err }

// Sync flushes a folder.
func (MacOS) Sync(folder string) error {
	return Sync(folder)
}
