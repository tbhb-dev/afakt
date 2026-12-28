// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/release"
)

// ErrForeign reports something in the places of the commands.
var ErrForeign = errors.New("files in the way: move them, then run \"afaktup install\" again")

// Install installs the newest release, or repairs it. It returns the version whose
// afakt runs afterwards.
func (u Updater) Install(ctx context.Context) (string, error) {
	// First, so that nothing is downloaded in vain.
	foreign := u.Installation.Foreign(ctx)
	if len(foreign) > 0 {
		return "", fmt.Errorf("%w: %s", ErrForeign, strings.Join(foreign, ", "))
	}

	lock, err := u.Installation.Lock(ctx, u.Notices)
	if err != nil {
		return "", fmt.Errorf("install: %w", err)
	}
	defer lock.Unlock(context.WithoutCancel(ctx))

	newest, err := u.newest(ctx)
	if err != nil {
		return "", fmt.Errorf("install: %w", err)
	}

	current, err := u.apply(ctx, newest, true, u.link)

	// The next update then tries at once. This claims none: only one that ran says so.
	if err == nil && u.State.Load(ctx).Error != "" {
		err = u.State.Save(ctx, release.Record{}) //nolint:exhaustruct_v5 // An empty one.
	}

	if err != nil {
		return "", fmt.Errorf("install %s: %w", newest.Version, err)
	}

	return current, nil
}

// apply brings the installation to a release. Each part looks at what's there, so
// it finishes what a stopped run left. It returns the version whose afakt runs
// afterwards, which can be newer than the list. The caller holds the lock.
//
// With repair, it downloads a version that's there anew. Without, it downloads only
// one that isn't. link runs for each program after its trial.
func (u Updater) apply(
	ctx context.Context, listed release.Release, repair bool,
	link func(context.Context, release.Program) error,
) (string, error) {
	current, updater, err := u.linked(ctx)
	if err != nil {
		return "", err
	}

	wanted, err := u.wanted(ctx, listed.Version, current, updater, repair)
	if err != nil {
		return "", err
	}

	// What has to stay is no failure, so this only tells a person about that.
	err = u.Installation.Clean(ctx, listed.Version)
	if err != nil {
		u.Notices.Warning(ctx, err.Error())
	}

	if wanted {
		err = u.add(ctx, listed)
		if err != nil {
			return "", err
		}
	}

	// Each program moves, and gets its command, after its own trial.
	version, currentErr := u.move(ctx, release.Current, current, listed.Version, link)
	_, updaterErr := u.move(ctx, release.Updater, updater, listed.Version, link)

	return version, errors.Join(currentErr, updaterErr)
}

// wanted reports whether to download version. A repair leaves out a release that no
// link would lead to, such as one from a list that's older than the installation.
func (u Updater) wanted(
	ctx context.Context, version, current, updater string, repair bool,
) (bool, error) {
	if !repair {
		installed, err := u.Installation.Has(ctx, version)

		return !installed, errors.Join(err)
	}

	return current == version || moves(version, current, updater), nil
}

// add verifies the signature of a release, and only then downloads its bundle and
// adds it as a version, or repairs that version.
func (u Updater) add(ctx context.Context, listed release.Release) error {
	err := u.verify(ctx, listed)
	if err != nil {
		return err
	}

	u.Notices.Downloading(ctx, listed.Version, listed.Platforms[u.Platform].Size)

	stage, err := u.Installation.Stage(ctx)
	if err != nil {
		return errors.Join(err)
	}
	// Also after a failure, so that a full disk gets its space back.
	defer stage.Clear(context.WithoutCancel(ctx))

	err = u.Bundles.Archive(ctx, listed, u.Platform, stage.Path())
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}

	return errors.Join(stage.Add(ctx, listed.Version))
}

// move brings a program from its version up to the listed one, and then runs link.
func (u Updater) move(
	ctx context.Context, program release.Program, version, listed string,
	link func(context.Context, release.Program) error,
) (string, error) {
	if newer(listed, version) {
		err := u.Installation.Try(ctx, program, listed)
		if err == nil {
			err = u.Installation.Use(ctx, program, listed)
		}

		if err != nil {
			return "", errors.Join(err)
		}

		version = listed
	}

	return version, link(ctx, program)
}

// link adds the command of a program, and warns if typing afakt starts another one.
func (u Updater) link(ctx context.Context, program release.Program) error {
	err := u.Installation.Link(ctx, program)
	if err != nil || program != release.Current {
		return errors.Join(err)
	}

	hidden := u.Installation.Hidden(ctx, u.Path)
	if hidden != "" {
		u.Notices.Warning(ctx, hidden)
	}

	return nil
}
