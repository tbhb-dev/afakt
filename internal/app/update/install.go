// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrForeign reports something in the places of the commands.
var ErrForeign = errors.New("files in the way: move them, then run \"afaktup install\" again")

// Install installs the newest release, or repairs it. It returns the version whose
// afakt runs afterwards.
func (u Updater) Install(ctx context.Context) (string, error) {
	// First, so that nothing is downloaded in vain.
	foreign := u.Folders.Foreign()
	if len(foreign) > 0 {
		return "", fmt.Errorf("%w: %s", ErrForeign, strings.Join(foreign, ", "))
	}

	unlock, err := u.Folders.Lock(ctx)
	if err != nil {
		return "", fmt.Errorf("install: %w", err)
	}
	defer unlock()

	newest, err := u.Releases.Newest(ctx)
	if err != nil {
		return "", fmt.Errorf("install: %w", err)
	}

	current, err := u.apply(ctx, newest, true, u.Programs.LinkCurrent, u.Programs.LinkUpdater)

	// The next update then tries at once. This claims none: only one that ran says so.
	if err == nil && u.State.Load().Error != "" {
		err = u.State.Save(Record{}) //nolint:exhaustruct_v5 // An empty one.
	}

	if err != nil {
		return "", fmt.Errorf("install %s: %w", newest.Version(), err)
	}

	return current, nil
}

// apply brings the installation to release. Each part looks at what's there, so it
// finishes what a stopped run left. It returns the version whose afakt runs
// afterwards, which can be newer than the list. The caller holds the lock.
//
// With repair, it downloads a version that's there anew. Without, it downloads only
// one that isn't. linkCurrent and linkUpdater run after the trial of their program.
//
//nolint:wrapcheck // The caller names the release.
func (u Updater) apply(
	ctx context.Context, release Release, repair bool, linkCurrent, linkUpdater func() error,
) (string, error) {
	current, updater, err := u.linked()
	if err != nil {
		return "", err
	}

	wanted, err := u.wanted(release, current, updater, repair)
	if err != nil {
		return "", err
	}

	u.Folders.Clean(release.Version())

	if wanted {
		err = release.Verify(ctx)
		if err == nil {
			err = release.Install(ctx)
		}
	}

	if err != nil {
		return "", err
	}

	// Each program moves, and gets its command, after its own trial.
	version, currentErr := move(ctx, release, current, u.Programs.UseCurrent, linkCurrent)
	_, updaterErr := move(ctx, release, updater, u.Programs.UseUpdater, linkUpdater)

	return version, errors.Join(currentErr, updaterErr)
}

// wanted reports whether to download release. A repair leaves out a release that no
// link would lead to, such as one from a list that's older than the installation.
func (u Updater) wanted(release Release, current, updater string, repair bool) (bool, error) {
	if !repair {
		installed, err := u.Folders.Has(release.Version())

		return !installed, errors.Join(err)
	}

	return current == release.Version() || moves(release, current, updater), nil
}

// move brings a program up to date, and then runs link.
func move(
	ctx context.Context, release Release, version string,
	use func(context.Context, string) error, link func() error,
) (string, error) {
	if newer(release, version) {
		err := use(ctx, release.Version())
		if err != nil {
			return "", errors.Join(err)
		}

		version = release.Version()
	}

	return version, errors.Join(link())
}
