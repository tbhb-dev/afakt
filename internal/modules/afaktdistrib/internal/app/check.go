// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package update installs releases of afakt and keeps them up to date.
package update

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/mod/semver"

	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

// Releases is the signed list.
type Releases interface {
	Newest(ctx context.Context) (release.Release, error)
}

// Bundles downloads the bundle of one platform.
type Bundles interface {
	// Signature returns the signature of the bundle, and downloads nothing large.
	Signature(ctx context.Context, listed release.Release, platform string) ([]byte, error)
	// Archive writes the bundle to the new file path, and checks that it has the
	// listed digest.
	Archive(ctx context.Context, listed release.Release, platform, path string) error
}

// Verifier checks that signature is the publisher's for the bundle's listed digest.
type Verifier interface {
	Verify(ctx context.Context, listed release.Release, platform string, signature []byte) error
}

// Installation is the installed versions, the two links to them, and the commands
// that lead through the links. The caller holds the lock for a change.
type Installation interface {
	// Foreign returns the paths of the commands where something else is in the way.
	Foreign(ctx context.Context) []string
	// Lock waits until no other afaktup changes anything. It tells notices once if
	// it has to wait.
	Lock(ctx context.Context, notices Notices) (Lock, error)
	// LinkedHere is the version that program runs from, or nothing before the
	// first install.
	LinkedHere(ctx context.Context, program release.Program) (string, error)
	// Has reports whether version is installed.
	Has(ctx context.Context, version string) (bool, error)
	// Clean removes what a stopped run left behind, and the versions that nothing
	// uses, apart from next. Its error only says what had to stay.
	Clean(ctx context.Context, next string) error
	// Stage returns a new place for a download.
	Stage(ctx context.Context) (Stage, error)
	// Try tries program of version. An afaktup has to check for an update with a
	// copy of the state.
	Try(ctx context.Context, program release.Program, version string) error
	// Use makes the link of program lead to version.
	Use(ctx context.Context, program release.Program, version string) error
	// Link adds the command that leads through the link of program.
	Link(ctx context.Context, program release.Program) error
	// Hidden says why typing afakt doesn't start the installed one, with this value
	// of PATH, or returns nothing if it does.
	Hidden(ctx context.Context, path string) string
}

// Lock keeps every other afaktup away until Unlock.
type Lock interface {
	Unlock(ctx context.Context)
}

// Stage is a place for one bundle that isn't installed yet.
type Stage interface {
	// Path is where the bundle goes.
	Path() string
	// Add installs the bundle as version, or repairs that version.
	Add(ctx context.Context, version string) error
	// Clear removes everything in this place.
	Clear(ctx context.Context)
}

// Notices is what a person should know while a command runs.
type Notices interface {
	// Waiting says that another afaktup runs.
	Waiting(ctx context.Context)
	// Downloading names the version, and the size of its bundle in bytes.
	Downloading(ctx context.Context, version string, size int64)
	Warning(ctx context.Context, text string)
}

// Updater does the work of afaktup's commands.
type Updater struct {
	Releases     Releases
	Bundles      Bundles
	Verifier     Verifier
	Installation Installation
	State        State
	Schedule     Schedule
	Notices      Notices
	Platform     string // This system, as the list names it.
	Path         string // The value of PATH.
	Now          func() time.Time
	// Limit bounds what a command does apart from a download, and again what comes
	// after one. A download has only the command's context.
	Limit func(context.Context) (context.Context, context.CancelFunc)
}

var errVersion = errors.New("invalid release version")

// Check compares the installed versions with the list. For an update, it also
// checks that this afaktup can verify the release. It starts no program and takes
// no lock: a new afaktup has to pass it before it becomes the updater, while the
// old one holds the lock.
func (u Updater) Check(ctx context.Context) (release.Status, error) {
	var status release.Status

	ctx, stop := u.Limit(ctx)
	defer stop()

	current, updater, err := u.linked(ctx)
	if err != nil {
		return status, fmt.Errorf("check: %w", err)
	}

	newest, err := u.newest(ctx)
	if err != nil {
		return status, fmt.Errorf("check: %w", err)
	}

	status = release.Status{
		Current: current, Updater: updater, Newest: newest.Version,
		Update: moves(newest.Version, current, updater),
	}

	if status.Update {
		err = u.verify(ctx, newest)
	}

	if err != nil {
		return status, fmt.Errorf("check %s: %w", status.Newest, err)
	}

	return status, nil
}

// newest returns the newest listed release, whose version can be compared.
func (u Updater) newest(ctx context.Context) (release.Release, error) {
	listed, err := u.Releases.Newest(ctx)
	if err == nil && !semver.IsValid(listed.Version) {
		err = fmt.Errorf("%w: %.100q", errVersion, listed.Version)
	}

	return listed, errors.Join(err)
}

// verify checks the signature of the bundle's listed digest. It downloads nothing
// large.
func (u Updater) verify(ctx context.Context, listed release.Release) error {
	signature, err := u.Bundles.Signature(ctx, listed, u.Platform)
	if err != nil {
		return fmt.Errorf("download the signature: %w", err)
	}

	return errors.Join(u.Verifier.Verify(ctx, listed, u.Platform, signature))
}

// linked returns the versions whose afakt and afaktup run.
func (u Updater) linked(ctx context.Context) (string, string, error) {
	current, currentErr := u.Installation.LinkedHere(ctx, release.Current)
	updater, updaterErr := u.Installation.LinkedHere(ctx, release.Updater)

	return current, updater, errors.Join(currentErr, updaterErr)
}

// moves reports whether a link is missing or older than version.
func moves(version, current, updater string) bool {
	return newer(version, current) || newer(version, updater)
}

func newer(version, installed string) bool {
	return installed == "" || semver.Compare(version, installed) > 0
}
