// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package programs is the driver for installed programs on Linux.
package programs

import (
	"path/filepath"
	"runtime"

	"go.tbhb.dev/afakt/internal/driver/programs"
)

var _ programs.Driver = Driver{}

// Driver finds and links the programs of one user.
type Driver struct{}

// Folders follows the XDG base directories. They have no variable for commands.
func (Driver) Folders(lookup programs.Lookup) (programs.Folders, error) {
	home, _ := lookup("HOME")
	if !filepath.IsAbs(home) {
		return programs.Folders{}, programs.ErrNoHome
	}

	data, _ := lookup("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}

	return programs.Folders{
		Root:     filepath.Join(data, "afaktup"),
		Commands: filepath.Join(home, ".local", "bin"),
	}, nil
}

// Platform returns the name of this system in a release.
func (Driver) Platform() string { return "linux_" + runtime.GOARCH }

// Executable returns name, because programs have no suffix here.
func (Driver) Executable(name string) string { return name }

// CheckWorkloads returns nil, because workloads run here.
func (Driver) CheckWorkloads() error { return nil }

// Point moves a symbolic link.
func (Driver) Point(link, target string) error {
	return programs.Point(link, target) //nolint:wrapcheck // It names the link.
}

// Sync flushes a folder.
func (Driver) Sync(folder string) error {
	return programs.Sync(folder) //nolint:wrapcheck // It names the folder.
}
