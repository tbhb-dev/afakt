// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/windows"
)

var _ Driver = Windows{}

var errWorkloads = errors.New("local workloads require macOS or Linux")

// Windows finds the programs of one user. It can't make links yet, so nothing can
// be installed with it.
type Windows struct{}

// New returns the driver of this system.
func New() Windows { return Windows{} }

// Folders asks Windows and not the environment, where LOCALAPPDATA can be wrong.
func (Windows) Folders(Lookup) (Folders, error) {
	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return Folders{}, fmt.Errorf("resolve LocalAppData: %w", err)
	}

	root := filepath.Join(local, "Programs", "afakt")

	return Folders{Root: root, Commands: filepath.Join(root, "bin")}, nil
}

// Platform returns the name of this system in a release.
func (Windows) Platform() string { return "windows_" + runtime.GOARCH }

// Executable adds the suffix that Windows needs to run a program.
func (Windows) Executable(name string) string { return name + ".exe" }

// CheckWorkloads returns an error, because afakt-workload can't start a VM here yet.
func (Windows) CheckWorkloads() error { return errWorkloads }

// Point returns [errors.ErrUnsupported]. Symbolic links need a privilege here, and
// nothing makes junctions yet.
func (Windows) Point(link, target string) error {
	return fmt.Errorf("point %q at %q: %w", link, target, errors.ErrUnsupported)
}

// Sync does nothing, because Point makes no links that it could put on the disk.
func (Windows) Sync(string) error { return nil }
