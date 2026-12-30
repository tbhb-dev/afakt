// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package wiring is what the server gets from the module of models: the profile manager,
// as a type of its own that has no method beyond the interface's.
package wiring

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/app"
)

// ProfileManager is the module's [models.ProfileManager].
type ProfileManager struct{ profiles *app.Service }

var _ models.ProfileManager = (*ProfileManager)(nil)

// NewProfileManager returns the [models.ProfileManager] of the module, on its profiles.
func NewProfileManager(profiles *app.Service) *ProfileManager {
	return &ProfileManager{profiles}
}

// Create returns what [models.ProfileManager] says.
func (f *ProfileManager) Create(
	ctx context.Context, projectID, provider, name, secretID string,
) (models.View, error) {
	view, err := f.profiles.Create(ctx, projectID, provider, name, secretID)
	if err != nil {
		return models.View{}, fmt.Errorf("models: %w", err)
	}

	return view, nil
}

// List returns what [models.ProfileManager] says.
func (f *ProfileManager) List(
	ctx context.Context, projectID, secretID string,
) ([]models.View, error) {
	views, err := f.profiles.List(ctx, projectID, secretID)
	if err != nil {
		return nil, fmt.Errorf("models: %w", err)
	}

	return views, nil
}

// Get returns what [models.ProfileManager] says.
func (f *ProfileManager) Get(
	ctx context.Context, projectID string, key models.Lookup,
) (models.View, error) {
	view, err := f.profiles.Get(ctx, projectID, key)
	if err != nil {
		return models.View{}, fmt.Errorf("models: %w", err)
	}

	return view, nil
}

// Update returns what [models.ProfileManager] says.
func (f *ProfileManager) Update(
	ctx context.Context, projectID string, key models.Lookup,
	profileID string, revision uint64, secretID string,
) (models.View, error) {
	view, err := f.profiles.Update(ctx, projectID, key, profileID, revision, secretID)
	if err != nil {
		return models.View{}, fmt.Errorf("models: %w", err)
	}

	return view, nil
}

// Delete returns what [models.ProfileManager] says.
func (f *ProfileManager) Delete(
	ctx context.Context, projectID string, key models.Lookup,
	profileID string, revision uint64,
) error {
	err := f.profiles.Delete(ctx, projectID, key, profileID, revision)
	if err != nil {
		return fmt.Errorf("models: %w", err)
	}

	return nil
}
