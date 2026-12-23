// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package installation keeps afakt's installed versions side by side, each in
// its own folder, and points one fixed path at the current one.
//
// The root folder holds versions/, the current link to one of them, the name of
// the previous one and a lock. On Linux and macOS, links in a folder on PATH lead
// through the current link, so that one rename switches both programs. On
// Windows the current link is a directory junction, which itself goes on PATH.
package installation

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/support/files"
)

const (
	folderMode = 0o700
	// Leftovers of a run that stopped half way have these prefixes.
	adding, removing = ".new-", ".old-"
	windowsOS        = "windows"
)

var (
	// ErrForeign reports a file or a link that isn't the installation's own.
	ErrForeign = errors.New("not made by afaktup, so it stays untouched")
	// ErrNotInstalled reports a version that has no complete folder.
	ErrNotInstalled = errors.New("the version isn't installed")
	// ErrCurrent reports an attempt to remove the current version.
	ErrCurrent = errors.New("the current version can't be removed")

	errVersion = errors.New("not a version name")
	errHome    = errors.New("no absolute folder to install into")

	// A version names a folder. Windows drops a trailing dot.
	versionName = regexp.MustCompile(`^[0-9A-Za-z]([0-9A-Za-z.+_-]{0,98}[0-9A-Za-z_-])?$`)
)

// Installation is the versions of one user.
type Installation struct{ root, links string }

// New returns the installation under root, with links to the current programs in
// links. An empty links makes none. Both folders are absolute.
func New(root, links string) Installation { return Installation{root: root, links: links} }

// Default returns this user's installation in the system's usual folders.
func Default() (Installation, error) { return locate(runtime.GOOS, os.Getenv) }

func locate(system string, getenv func(string) string) (Installation, error) {
	home := getenv("HOME")

	var data, links string

	switch system {
	case windowsOS:
		data = getenv("LOCALAPPDATA")
		if filepath.IsAbs(data) {
			return New(filepath.Join(data, "Programs", "afakt"), ""), nil
		}
	case "darwin":
		data, links = filepath.Join(home, "Library", "Application Support", "dev.afakt"), home
	default:
		data, links = getenv("XDG_DATA_HOME"), home
		// The XDG rules ignore a relative path.
		if !filepath.IsAbs(data) {
			data = filepath.Join(home, ".local", "share")
		}

		data = filepath.Join(data, "afakt")
	}

	if !filepath.IsAbs(links) || !filepath.IsAbs(data) {
		return Installation{}, errHome
	}

	return New(data, filepath.Join(links, ".local", "bin")), nil
}

// Add unpacks a verified bundle into the version's own folder, which appears
// complete or not at all. For an installed version, it restores what's missing or
// changed.
func (i Installation) Add(version string, archive io.Reader) error {
	return i.locked(version, func(folder string) error {
		err := i.sweep()
		if err != nil {
			return err
		}

		staging, err := os.MkdirTemp(i.versions(), adding)
		if err != nil {
			return fmt.Errorf("add %s: %w", version, err)
		}

		defer func() { _ = os.RemoveAll(staging) }() // It's gone after a rename.

		err = unpack(archive, staging)
		if err != nil {
			return fmt.Errorf("add %s: %w", version, err)
		}

		info, err := os.Lstat(folder)

		switch {
		case errors.Is(err, os.ErrNotExist):
			err = errors.Join(os.Rename(staging, folder), syncFolder(i.versions()))
		case err == nil && info.IsDir():
			err = repair(staging, folder)
		case err == nil:
			err = fmt.Errorf("%s: %w", folder, ErrForeign)
		}

		if err != nil {
			return fmt.Errorf("add %s: %w", version, err)
		}

		return nil
	})
}

// Use points the fixed path at an installed version in one step. It changes
// nothing when a file or a link in its way isn't its own.
func (i Installation) Use(version string) error {
	return i.locked(version, func(folder string) error {
		for _, name := range members() {
			info, err := os.Lstat(filepath.Join(folder, name.file))
			if err != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("%s: %w", version, ErrNotInstalled)
			}
		}

		missing, err := i.missingLinks()
		if err == nil {
			err = i.switchTo(version, folder)
		}

		for _, link := range missing {
			if err == nil {
				err = os.Symlink(filepath.Join(i.currentLink(), filepath.Base(link)), link)
			}
		}

		if err != nil {
			return fmt.Errorf("use %s: %w", version, err)
		}

		return nil
	})
}

// Current returns the version that the fixed path leads to, or "" before the
// first [Installation.Use].
func (i Installation) Current() (string, error) {
	target, err := os.Readlink(i.currentLink())
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	if err != nil || filepath.Dir(target) != i.versions() {
		return "", fmt.Errorf("%s: %w", i.currentLink(), ErrForeign)
	}

	return filepath.Base(target), nil
}

// Previous returns the version that was current before this one, or "" if there
// was none or it has been removed.
func (i Installation) Previous() (string, error) {
	name, err := os.ReadFile(i.previousFile())
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("find the previous version: %w", err)
	}

	current, err := i.Current()
	if err != nil {
		return "", err
	}

	installed, err := i.Versions()
	if err != nil || string(name) == current || !slices.Contains(installed, string(name)) {
		return "", err
	}

	return string(name), nil
}

// Versions returns the installed versions, in the order of their names.
func (i Installation) Versions() ([]string, error) {
	entries, err := os.ReadDir(i.versions())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("list the versions: %w", err)
	}

	var versions []string

	for _, entry := range entries {
		if entry.IsDir() && versionName.MatchString(entry.Name()) {
			versions = append(versions, entry.Name())
		}
	}

	return versions, nil
}

// Remove deletes an installed version other than the current one.
func (i Installation) Remove(version string) error {
	return i.locked(version, func(folder string) error {
		info, err := os.Lstat(folder)
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s: %w", version, ErrNotInstalled)
		}

		if err != nil || !info.IsDir() {
			return fmt.Errorf("%s: %w", folder, errors.Join(ErrForeign, err))
		}

		err = i.refuseCurrent(version, info)
		if err != nil {
			return err
		}

		err = i.sweep()
		if err != nil {
			return err
		}

		// Renamed first, so that no half of a version is ever listed.
		gone := filepath.Join(i.versions(), removing+version)

		err = os.Rename(folder, gone)
		if err == nil {
			err = os.RemoveAll(gone)
		}

		if err != nil {
			return fmt.Errorf("remove %s: %w", version, err)
		}

		return nil
	})
}

// switchTo moves the current link to the version's folder.
func (i Installation) switchTo(version, folder string) error {
	current, err := i.Current()
	if err != nil || current == version {
		return err
	}

	// Written first, so that a crash can't switch and forget.
	if current != "" {
		err = replaceFile(i.previousFile(), current)
	}

	if err == nil {
		err = errors.Join(setLink(i.currentLink(), folder), syncFolder(i.root))
	}

	return err
}

// missingLinks returns the links that Use has to make, and refuses anything else
// in their places.
func (i Installation) missingLinks() ([]string, error) {
	if i.links == "" {
		return nil, nil
	}

	err := os.MkdirAll(i.links, folderMode)
	if err != nil {
		return nil, fmt.Errorf("make the folder of links: %w", err)
	}

	var missing []string

	for _, member := range members() {
		if !member.program {
			continue
		}

		link := filepath.Join(i.links, member.file)
		target, err := os.Readlink(link)

		switch {
		case errors.Is(err, os.ErrNotExist):
			missing = append(missing, link)
		case err != nil || target != filepath.Join(i.currentLink(), member.file):
			return nil, fmt.Errorf("%s: %w", link, ErrForeign)
		}
	}

	return missing, nil
}

// refuseCurrent fails for the folder that the current link leads to.
func (i Installation) refuseCurrent(version string, folder os.FileInfo) error {
	current, err := i.Current()
	if err != nil || current == "" {
		return err
	}

	// The same folder can go by names that differ in case.
	used, err := os.Stat(i.currentLink())
	if err != nil {
		return fmt.Errorf("find the current version: %w", err)
	}

	if os.SameFile(used, folder) {
		return fmt.Errorf("%s: %w", version, ErrCurrent)
	}

	return nil
}

// locked runs change on a version's folder while no other run changes anything.
func (i Installation) locked(version string, change func(folder string) error) (err error) {
	if !versionName.MatchString(version) {
		return fmt.Errorf("%q: %w", version, errVersion)
	}

	lockFile := filepath.Join(i.root, "lock")

	err = os.MkdirAll(i.versions(), folderMode)
	if err == nil {
		err = files.Create(lockFile)
	}

	if err != nil {
		return fmt.Errorf("prepare %s: %w", i.root, err)
	}

	lock, err := files.WaitLock(lockFile, files.Exclusive)
	if err != nil {
		return fmt.Errorf("lock %s: %w", i.root, err)
	}

	defer func() { err = errors.Join(err, lock.Unlock()) }()

	return change(filepath.Join(i.versions(), version))
}

// sweep removes leftovers. Only the holder of the lock makes them, so none are
// in use.
func (i Installation) sweep() error {
	entries, err := os.ReadDir(i.versions())

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), adding) || strings.HasPrefix(entry.Name(), removing) {
			err = errors.Join(err, os.RemoveAll(filepath.Join(i.versions(), entry.Name())))
		}
	}

	if err != nil {
		return fmt.Errorf("remove leftovers: %w", err)
	}

	return nil
}

func (i Installation) versions() string     { return filepath.Join(i.root, "versions") }
func (i Installation) currentLink() string  { return filepath.Join(i.root, "current") }
func (i Installation) previousFile() string { return filepath.Join(i.root, "previous") }

// replaceFile writes content to path in one step.
func replaceFile(path, content string) error {
	file, err := os.CreateTemp(filepath.Dir(path), adding)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	defer func() { _ = os.Remove(file.Name()) }() // It's gone after a rename.

	_, err = file.WriteString(content)

	err = errors.Join(err, file.Sync(), file.Close())
	if err == nil {
		err = os.Rename(file.Name(), path)
	}

	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}
