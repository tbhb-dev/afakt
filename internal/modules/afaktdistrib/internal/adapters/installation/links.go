// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

// ErrForeign reports something in the place of a command that afaktup didn't put
// there.
var ErrForeign = errors.New("afaktup didn't make this, so it stays")

// link is the path of a link in the root folder.
func (i Installation) link(name release.Program) string {
	return filepath.Join(i.Root, string(name))
}

// Linked reads the version named by link, even if the target is gone.
func (i Installation) Linked(link release.Program) (string, error) {
	target, err := os.Readlink(i.link(link))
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
func (i Installation) LinkedHere(_ context.Context, link release.Program) (string, error) {
	version, err := i.Linked(link)
	if err != nil || version == "" {
		return "", err
	}

	target, targetErr := os.Stat(i.link(link))
	folder, folderErr := os.Stat(i.Folder(version))

	if errors.Is(targetErr, os.ErrNotExist) {
		targetErr = nil
	}

	if errors.Is(folderErr, os.ErrNotExist) {
		folderErr = nil
	}

	err = errors.Join(targetErr, folderErr)
	if err != nil || target == nil || !target.IsDir() || !os.SameFile(target, folder) {
		return "", i.driver.Explain(err)
	}

	return version, nil
}

// Use makes link lead to version, which must be installed.
func (i Installation) Use(_ context.Context, link release.Program, version string) error {
	return i.driver.Point(i.link(link), i.Folder(version))
}

// command is a link for the name that a person types. Its target never changes,
// because it leads through one of the links in the root folder.
type command struct{ link, target string }

// command is afakt through the current version, and afaktup through the updater.
func (i Installation) command(link release.Program) command {
	name := "afakt"
	if link == release.Updater {
		name = "afaktup"
	}

	file := i.driver.Executable(name)

	return command{filepath.Join(i.Commands, file), filepath.Join(i.link(link), file)}
}

// inPlace reports whether the folder for the commands is the link to the current
// version, so there's no link to make for a command. The driver decides that.
func (i Installation) inPlace() bool { return i.Commands == i.link(release.Current) }

// Foreign returns the paths of the commands where something else is in the way: a
// file, a folder, or a link that leads elsewhere. Where the commands are the
// current version itself, that's its link's place with something else in it.
func (i Installation) Foreign(context.Context) []string {
	var found []string

	if i.inPlace() {
		_, err := os.Readlink(i.Commands)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			found = append(found, i.Commands)
		}

		return found
	}

	for _, command := range []command{i.command(release.Current), i.command(release.Updater)} {
		target, err := os.Readlink(command.link)
		if target != command.target && !errors.Is(err, os.ErrNotExist) {
			found = append(found, command.link)
		}
	}

	return found
}

// Link adds the command that leads through a link. It refuses to replace a foreign
// entry. Where the commands are the current version itself, it adds nothing, and
// starts afakt as a person does. Call it after the version there has passed its
// trial.
func (i Installation) Link(ctx context.Context, link release.Program) error {
	const shared = 0o755

	command, foreign := i.command(link), i.Foreign(ctx)
	if len(foreign) > 0 {
		return fmt.Errorf("%w: %s", ErrForeign, strings.Join(foreign, ", "))
	}

	if i.inPlace() {
		return i.startThroughLink(ctx, link)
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

// startThroughLink starts afakt through the current version's link. A system can
// refuse that to one session, although each program of the version passed its
// trial: the trial starts them in the version's own folder.
func (i Installation) startThroughLink(ctx context.Context, link release.Program) error {
	if link != release.Current {
		return nil
	}

	path := i.command(link).target

	_, err := tryProgram(ctx, os.Environ(), path, "--version")
	if err != nil {
		return fmt.Errorf("start afakt through its link: %w", i.driver.Explain(err))
	}

	return nil
}
