// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package programs is the driver for installed programs on Windows. It can't make
// links yet, so nothing can be installed with it.
package programs

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

var _ programs.Driver = Driver{}

var errWorkloads = errors.New("local workloads require macOS or Linux")

// Driver finds the programs of one user.
type Driver struct{}

// Folders asks Windows and not the environment, where LOCALAPPDATA can be wrong.
func (Driver) Folders(programs.Lookup) (programs.Folders, error) {
	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return programs.Folders{}, fmt.Errorf("resolve LocalAppData: %w", err)
	}

	root := filepath.Join(local, "Programs", "afakt")

	return programs.Folders{Root: root, Commands: filepath.Join(root, "bin")}, nil
}

// Platform returns the name of this system in a release.
func (Driver) Platform() string { return "windows_" + runtime.GOARCH }

// Executable adds the suffix that Windows needs to run a program.
func (Driver) Executable(name string) string { return name + ".exe" }

// CheckWorkloads returns an error, because afakt-workload can't start a VM here yet.
func (Driver) CheckWorkloads() error { return errWorkloads }

// Point returns [errors.ErrUnsupported]. Symbolic links need a privilege here, and
// nothing makes junctions yet.
func (Driver) Point(link, target string) error {
	return fmt.Errorf("point %q at %q: %w", link, target, errors.ErrUnsupported)
}

// Sync does nothing, because Point makes no links that it could put on the disk.
func (Driver) Sync(string) error { return nil }
