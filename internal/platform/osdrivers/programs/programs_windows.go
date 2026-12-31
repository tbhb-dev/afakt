// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// Tells the errortype analyzer that windows.Errno is compared by value.
var _ error = windows.Errno(0)

var _ Driver = Windows{}

// untrustedMountPoint is ERROR_UNTRUSTED_MOUNT_POINT, which golang.org/x/sys
// doesn't have. Redirection Guard gives it to a process that follows a junction
// which somebody without administrator's rights made, as in a session of Windows'
// own SSH server.
const untrustedMountPoint = windows.Errno(448)

// Windows finds and links the programs of one user. Its links are NTFS junctions,
// which need no privilege.
type Windows struct{}

// New returns the driver of this system.
func New() Windows { return Windows{} }

// Folders puts the programs below LOCALAPPDATA. A person types the programs in the
// link to the current version: a link to a file needs administrator's rights or
// Developer Mode, a .cmd file breaks quoting and Ctrl-C, and a hard link breaks how
// a program finds its own version.
func (Windows) Folders(lookup Lookup) (Folders, error) {
	local, _ := lookup("LOCALAPPDATA")
	if !filepath.IsAbs(local) {
		return Folders{}, ErrNoHome
	}

	root := filepath.Join(local, "Programs", "afakt")

	return Folders{Root: root, Commands: filepath.Join(root, "current")}, nil
}

// Platform returns the name of this system in a release.
func (Windows) Platform() string { return "windows_" + runtime.GOARCH }

// Executable adds the suffix that Windows needs to run a program.
func (Windows) Executable(name string) string { return name + ".exe" }

// Point moves a junction. One that exists gets its new target in place, so it's
// never missing. A new one gets its target beside its place, with .next at the end
// of its name. Target is absolute.
func (Windows) Point(link, target string) error {
	next := link + ".next"

	exists, err := isJunction(link)
	if err != nil {
		return err
	}

	// A run that stopped before the rename left this one.
	leftover, err := isJunction(next)
	if err != nil {
		return err
	}

	if leftover {
		err = os.Remove(next)
	}

	switch {
	case err != nil:
	case exists:
		err = setTarget(link, target)
	default:
		err = makeJunction(link, next, target)
	}

	if err != nil {
		return fmt.Errorf("point %q at %q: %w", link, target, err)
	}

	return nil
}

// IsLink accepts a junction, and no symbolic link.
func (Windows) IsLink(name string) (bool, error) { return isJunction(name) }

// LocksHoldFolders returns true: Windows renames no folder with an open file
// below it.
func (Windows) LocksHoldFolders() bool { return true }

// Explain adds the way out to the error about a junction that this process doesn't
// follow.
func (Windows) Explain(err error) error {
	if !errors.Is(err, untrustedMountPoint) {
		return err
	}

	return fmt.Errorf("%w: this session follows no junction that was made without "+
		"administrator's rights, so delete the junctions \"current\" and \"updater\", "+
		"and run \"afaktup install\" from an administrator's session", err)
}

// Sync does nothing: Windows flushes no folder through a handle that an ordinary
// program gets, and NTFS keeps a journal of its names.
func (Windows) Sync(string) error { return nil }

// isJunction returns false if nothing has the name, and [ErrNotLink] if something
// other than a junction has it.
func isJunction(name string) (bool, error) {
	info, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("inspect link: %w", err)
	}

	// Go calls a junction irregular. It reads the target of no other such file.
	if info.Mode()&os.ModeIrregular != 0 {
		_, err = os.Readlink(name)
		if err == nil {
			return true, nil
		}
	}

	return false, fmt.Errorf("%q: %w", name, ErrNotLink)
}

// makeJunction makes the junction at next, and then gives it its name.
func makeJunction(link, next, target string) error {
	err := os.Mkdir(next, 0) // Windows doesn't use the mode.
	if err != nil {
		return fmt.Errorf("make junction: %w", err)
	}

	err = setTarget(next, target)
	if err == nil {
		err = os.Rename(next, link)
	}

	if err != nil {
		// An empty folder left here would pass for somebody else's.
		err = errors.Join(err, os.Remove(next))
	}

	return err
}

// setTarget turns the empty folder or the junction at name into a junction that
// leads to target.
func setTarget(name, target string) error {
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return fmt.Errorf("set target: %w", err)
	}

	// Sharing everything, so that nobody who reads the junction is in the way.
	handle, err := windows.CreateFile(path, windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return fmt.Errorf("set target: %w", err)
	}

	data := winio.EncodeReparsePoint(&winio.ReparsePoint{
		Target: target, IsMountPoint: true, IsLxSymlink: false,
	})

	var size uint32

	err = windows.DeviceIoControl(handle, windows.FSCTL_SET_REPARSE_POINT,
		&data[0], uint32(len(data)), nil, 0, &size, nil)

	err = errors.Join(err, windows.CloseHandle(handle))
	if err != nil {
		return fmt.Errorf("set target: %w", err)
	}

	return nil
}
