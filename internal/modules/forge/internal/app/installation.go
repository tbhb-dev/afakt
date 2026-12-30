// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/domain"
)

// InstallationStore keeps the installations.
type InstallationStore interface {
	// SaveInstallation inserts an installation unless its connection has one with
	// its ID at the forge. Of one that's there, it updates the account's name and
	// the state. It writes history and an event only for what changed.
	SaveInstallation(
		ctx context.Context, installation forge.Installation, stamp Stamp,
	) (forge.Installation, error)
}

// Installations has the use cases of installations.
type Installations struct {
	store InstallationStore
	now   func() time.Time
}

// NewInstallations returns the use cases over a store and a clock.
func NewInstallations(store InstallationStore, now func() time.Time) *Installations {
	return &Installations{store: store, now: now}
}

// Save keeps an installation, as the server syncs it from the forge. It takes one
// without an ID, and returns it with the ID that afakt has for it.
func (i *Installations) Save(
	ctx context.Context, installation forge.Installation,
) (forge.Installation, error) {
	err := saveSynced(
		ctx,
		&installation,
		domain.NormalizeInstallation,
		i.store.SaveInstallation,
		i.now,
	)
	if err != nil {
		return forge.Installation{}, fmt.Errorf("save installation: %w", err)
	}

	return installation, nil
}
