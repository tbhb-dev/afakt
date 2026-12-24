// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package update installs releases of afakt and keeps them up to date.
package update

import (
	"context"
	"errors"
	"fmt"
)

// Release is one listed release, for this system.
type Release interface {
	Version() string
	// Newer reports whether this release is newer than version.
	Newer(version string) bool
	// Verify checks the signature of the bundle's listed digest. It downloads
	// nothing large.
	Verify(ctx context.Context) error
}

// Releases is the signed list.
type Releases interface {
	Newest(ctx context.Context) (Release, error)
}

// Programs are the installed versions, and the two links to them.
type Programs interface {
	// Current is the version whose afakt runs, or nothing before the first install.
	Current() (string, error)
	// Updater is the version whose afaktup runs.
	Updater() (string, error)
}

// Updater does the work of afaktup's commands.
type Updater struct {
	Releases Releases
	Programs Programs
}

// Status is what a check finds.
type Status struct {
	Current, Updater string // Empty before the first install.
	Newest           string
	Update           bool // One of the two is older than the newest, or missing.
}

// Check compares the installed versions with the list. For an update, it also
// checks that this afaktup can verify the release. It starts no program and takes
// no lock: a new afaktup has to pass it before it becomes the updater, while the
// old one holds the lock.
func (u Updater) Check(ctx context.Context) (Status, error) {
	var status Status

	current, currentErr := u.Programs.Current()
	updater, updaterErr := u.Programs.Updater()

	err := errors.Join(currentErr, updaterErr)
	if err != nil {
		return status, fmt.Errorf("check: %w", err)
	}

	newest, err := u.Releases.Newest(ctx)
	if err != nil {
		return status, fmt.Errorf("check: %w", err)
	}

	status = Status{
		Current: current, Updater: updater, Newest: newest.Version(),
		Update: newer(newest, current) || newer(newest, updater),
	}

	if status.Update {
		err = newest.Verify(ctx)
	}

	if err != nil {
		return status, fmt.Errorf("check %s: %w", status.Newest, err)
	}

	return status, nil
}

func newer(release Release, installed string) bool {
	return installed == "" || release.Newer(installed)
}
