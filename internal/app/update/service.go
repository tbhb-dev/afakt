// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update

import (
	"context"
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
// person has to know or do, if anything.
func (u Updater) EnableUpdater(ctx context.Context) (string, error) {
	updater, err := u.Programs.Updater()
	if err == nil && updater == "" {
		err = ErrNotInstalled
	}

	var note string
	if err == nil {
		note, err = u.Schedule.Enable(ctx)
	}

	if err != nil {
		return "", fmt.Errorf("enable the updater: %w", err)
	}

	return note, nil
}

// DisableUpdater ends that. It never has a note.
func (u Updater) DisableUpdater(ctx context.Context) (string, error) {
	err := u.Schedule.Disable(ctx)
	if err != nil {
		return "", fmt.Errorf("disable the updater: %w", err)
	}

	return "", nil
}
