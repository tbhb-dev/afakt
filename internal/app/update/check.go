// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package update installs releases of afakt and keeps them up to date.
package update

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Release is one listed release, for this system.
type Release interface {
	Version() string
	// Newer reports whether this release is newer than version.
	Newer(version string) bool
	// Verify checks the signature of the bundle's listed digest. It downloads
	// nothing large.
	Verify(ctx context.Context) error
	// Install downloads the bundle, checks its digest and adds it as a version, or
	// repairs that version. The caller holds the lock.
	Install(ctx context.Context) error
}

// Releases is the signed list.
type Releases interface {
	Newest(ctx context.Context) (Release, error)
}

// Programs are the links to the installed versions, and the commands that lead
// through them. The caller holds the lock for a change.
type Programs interface {
	// Current is the version whose afakt runs, or nothing before the first install.
	Current() (string, error)
	// Updater is the version whose afaktup runs.
	Updater() (string, error)
	// UseCurrent tries version's programs, and then makes it the current one.
	UseCurrent(ctx context.Context, version string) error
	// UseUpdater lets version's afaktup check for an update with a copy of the
	// state, and then makes it the updater.
	UseUpdater(ctx context.Context, version string) error
	// LinkCurrent and LinkUpdater add the commands that lead through those links.
	LinkCurrent() error
	LinkUpdater() error
	// Scheduled is the version whose afaktup the schedule starts, or nothing.
	Scheduled() (string, error)
	// UseScheduled makes version the one that the schedule starts.
	UseScheduled(version string) error
	// HandOver lets version's afaktup do an update, and ends it at the limit. An
	// error means that it didn't end with 0. The caller doesn't hold the lock.
	HandOver(ctx context.Context, version string) error
}

// Folders are the places that an installation changes.
type Folders interface {
	// Lock waits until no other afaktup changes anything. The function that it
	// returns ends the lock.
	Lock(ctx context.Context) (func(), error)
	// Foreign returns the paths of the commands where something else is in the way.
	Foreign() []string
	// Has reports whether version is installed.
	Has(version string) (bool, error)
	// Clean removes what a stopped run left behind, and the versions that nothing
	// uses, apart from next. What has to stay is no failure, so it only tells a
	// person about that.
	Clean(next string)
}

// Updater does the work of afaktup's commands.
type Updater struct {
	Releases Releases
	Programs Programs
	Folders  Folders
	State    State
	Schedule Schedule
	Now      func() time.Time
	// Own is the version of the running afaktup.
	Own string
	// Notice tells a person something while a command runs.
	Notice func(string)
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
