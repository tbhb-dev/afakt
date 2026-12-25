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
var ErrForeign = errors.New("afaktup didn't make these, so they stay. " +
	"Move them away, then run \"afaktup install\" again")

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

	current, err := u.apply(ctx, newest)
	if err == nil {
		err = u.Programs.LinkCommands()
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
//nolint:wrapcheck // The caller names the release.
func (u Updater) apply(ctx context.Context, release Release) (string, error) {
	u.Folders.Clean(release.Version())

	err := release.Verify(ctx)
	if err == nil {
		err = release.Install(ctx)
	}

	if err != nil {
		return "", err
	}

	// Each one moves without the other: a new afaktup may be what repairs afakt.
	err = errors.Join(
		move(ctx, release, u.Programs.Current, u.Programs.UseCurrent),
		move(ctx, release, u.Programs.Updater, u.Programs.UseUpdater),
	)
	if err != nil {
		return "", err
	}

	return u.Programs.Current()
}

// move makes a link lead to release if it's missing or leads to an older version.
func move(
	ctx context.Context, release Release,
	linked func() (string, error), use func(context.Context, string) error,
) error {
	version, err := linked()
	if err != nil || !newer(release, version) {
		return err
	}

	return use(ctx, release.Version())
}
