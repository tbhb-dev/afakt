// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Schedule runs the installed updater without anybody there. Nothing in afaktup
// update calls Enable: ending the running job first would keep a new definition
// from being written.
type Schedule interface {
	// Enable returns what a person has to know or do, if anything.
	Enable(ctx context.Context) (string, error)
	Disable(ctx context.Context) error
}

// Interval is the time between two unattended updates.
const Interval = 5 * time.Minute

// EnableUpdater lets the system run afaktup update from now on. It returns what a
// person has to know or do, if anything. It refuses without both afakt and
// afaktup, because each run would fail with nobody there to see it.
func (u Updater) EnableUpdater(ctx context.Context) (string, error) {
	unlock, err := u.Folders.Lock(ctx)
	if err != nil {
		return "", fmt.Errorf("enable the updater: %w", err)
	}
	defer unlock()

	current, updater, err := u.linked()
	if err == nil && (current == "" || updater == "") {
		err = ErrNotInstalled
	}

	if err == nil {
		err = u.Programs.UseScheduled(updater)
	}

	if err != nil {
		return "", fmt.Errorf("enable the updater: %w", err)
	}

	// The schedule's error already says what failed.
	note, err := u.Schedule.Enable(ctx)

	return note, errors.Join(err)
}

// DisableUpdater ends that. It never has a note.
func (u Updater) DisableUpdater(ctx context.Context) (string, error) {
	return "", errors.Join(u.Schedule.Disable(ctx))
}
