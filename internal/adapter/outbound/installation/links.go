// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The links in the root folder. Each leads to the folder of a version. Current and
// updater move apart from each other, so that a new afaktup can repair a broken
// afakt. Scheduled lags behind: it's the last one that an update proved.
const (
	// Current is the version whose afakt runs.
	Current = "current"
	// Updater is the version whose afaktup runs.
	Updater = "updater"
	// Scheduled is the version whose afaktup the schedule starts.
	Scheduled = "scheduled"
)

// ErrForeign reports something in the place of a command that afaktup didn't put
// there.
var ErrForeign = errors.New("afaktup didn't make this, so it stays")

// Linked reads the version named by link, even if the target is gone.
func (i Installation) Linked(link string) (string, error) {
	target, err := os.Readlink(filepath.Join(i.Root, link))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("read link: %w", err)
	}

	return filepath.Base(target), nil
}

// LinkedHere returns the version that link leads to in this installation.
// Missing or relocated folders can be repaired. Other errors stop the caller.
func (i Installation) LinkedHere(link string) (string, error) {
	version, err := i.Linked(link)
	if err != nil || version == "" {
		return "", err
	}

	target, targetErr := os.Stat(filepath.Join(i.Root, link))
	folder, folderErr := os.Stat(i.Folder(version))

	if errors.Is(targetErr, os.ErrNotExist) {
		targetErr = nil
	}

	if errors.Is(folderErr, os.ErrNotExist) {
		folderErr = nil
	}

	err = errors.Join(targetErr, folderErr)
	if err != nil || target == nil || !target.IsDir() || !os.SameFile(target, folder) {
		return "", err
	}

	return version, nil
}

// Use makes link lead to version, which must be installed.
func (i Installation) Use(link, version string) error {
	//nolint:wrapcheck // It names the link.
	return i.driver.Point(filepath.Join(i.Root, link), i.Folder(version))
}

// command is a link for the name that a person types. Its target never changes,
// because it leads through one of the links in the root folder.
type command struct{ link, target string }

func (i Installation) command(name, link string) command {
	file := i.driver.Executable(name)

	return command{filepath.Join(i.Commands, file), filepath.Join(i.Root, link, file)}
}

func (i Installation) commands() []command {
	return []command{i.command("afakt", Current), i.command("afaktup", Updater)}
}

// Command returns the path in the version that name's link follows. It stays the
// same through updates.
func (i Installation) Command(name string) string {
	file := i.driver.Executable(name)
	for _, command := range i.commands() {
		if filepath.Base(command.link) == file {
			return command.target
		}
	}

	return ""
}

// ScheduledCommand returns the afaktup that the schedule starts. No person types
// it.
func (i Installation) ScheduledCommand() string {
	return filepath.Join(i.Root, Scheduled, i.driver.Executable("afaktup"))
}

// Foreign returns the paths of the commands where something else is in the way: a
// file, a folder, or a link that leads elsewhere.
func (i Installation) Foreign() []string {
	var found []string

	for _, command := range i.commands() {
		target, err := os.Readlink(command.link)
		if target != command.target && !errors.Is(err, os.ErrNotExist) {
			found = append(found, command.link)
		}
	}

	return found
}

// LinkCurrent adds the command afakt after the current version has passed its trial.
func (i Installation) LinkCurrent() error { return i.linkCommand(i.command("afakt", Current)) }

// LinkUpdater adds the command afaktup after the updater version has passed its trial.
func (i Installation) LinkUpdater() error { return i.linkCommand(i.command("afaktup", Updater)) }

// linkCommand adds one command and refuses to replace a foreign entry.
func (i Installation) linkCommand(command command) error {
	const shared = 0o755

	foreign := i.Foreign()
	if len(foreign) > 0 {
		return fmt.Errorf("%w: %s", ErrForeign, strings.Join(foreign, ", "))
	}

	//nolint:gosec // Other programs have their commands in this folder, too.
	err := os.MkdirAll(i.Commands, shared)
	if err == nil {
		var target string

		target, err = os.Readlink(command.link)
		switch {
		case errors.Is(err, os.ErrNotExist):
			err = os.Symlink(command.target, command.link)
		case err == nil && target != command.target:
			err = fmt.Errorf("%w: %s", ErrForeign, command.link)
		}
	}

	if err == nil {
		err = i.driver.Sync(i.Commands)
	}

	if err != nil {
		return fmt.Errorf("link %q: %w", command.link, err)
	}

	return nil
}
