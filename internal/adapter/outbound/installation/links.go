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

// The links in the root folder. Each leads to the folder of a version. They move
// apart from each other, so that a new afaktup can repair a broken afakt.
const (
	// Current is the version whose afakt runs.
	Current = "current"
	// Updater is the version whose afaktup runs.
	Updater = "updater"
)

// ErrForeign reports something in the place of a command that afaktup didn't put
// there.
var ErrForeign = errors.New("afaktup didn't make this, so it stays")

// Linked returns the version that link leads to, or nothing without the link.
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

// Use makes link lead to version, which must be installed.
func (i Installation) Use(link, version string) error {
	//nolint:wrapcheck // It names the link.
	return i.driver.Point(filepath.Join(i.Root, link), i.Folder(version))
}

// command is a link for the name that a person types. Its target never changes,
// because it leads through one of the links in the root folder.
type command struct{ link, target string }

func (i Installation) commands() []command {
	afakt, afaktup := i.driver.Executable("afakt"), i.driver.Executable("afaktup")

	return []command{
		{filepath.Join(i.Commands, afakt), filepath.Join(i.Root, Current, afakt)},
		{filepath.Join(i.Commands, afaktup), filepath.Join(i.Root, Updater, afaktup)},
	}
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

// LinkCommands adds the missing links to the commands. It replaces nothing, and
// adds no link if one of the paths is [ErrForeign].
func (i Installation) LinkCommands() error {
	const shared = 0o755

	foreign := i.Foreign()
	if len(foreign) > 0 {
		return fmt.Errorf("%w: %s", ErrForeign, strings.Join(foreign, ", "))
	}

	//nolint:gosec // Other programs have their commands in this folder, too.
	err := os.MkdirAll(i.Commands, shared)

	for _, command := range i.commands() {
		if err == nil {
			_, err = os.Readlink(command.link)
		}

		if errors.Is(err, os.ErrNotExist) {
			err = os.Symlink(command.target, command.link)
		}
	}

	if err == nil {
		err = i.driver.Sync(i.Commands)
	}

	if err != nil {
		return fmt.Errorf("link the commands: %w", err)
	}

	return nil
}
