// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/app"
)

// Facade is the module's [models.ProfileManager].
type Facade struct{ profiles *app.Service }

var _ models.ProfileManager = Facade{profiles: nil}

// Facade returns what the server's API gets. It shares the gateway's profiles, so a deleted
// one also leaves the gateway's memory.
func (m *Module) Facade() Facade { return Facade{m.profiles} }

// Create returns what [models.ProfileManager] says.
func (f Facade) Create(
	ctx context.Context, projectID, provider, name, secretID string,
) (models.View, error) {
	view, err := f.profiles.Create(ctx, projectID, provider, name, secretID)
	if err != nil {
		return models.View{}, fmt.Errorf("models: %w", err)
	}

	return view, nil
}

// List returns what [models.ProfileManager] says.
func (f Facade) List(ctx context.Context, projectID, secretID string) ([]models.View, error) {
	views, err := f.profiles.List(ctx, projectID, secretID)
	if err != nil {
		return nil, fmt.Errorf("models: %w", err)
	}

	return views, nil
}

// Get returns what [models.ProfileManager] says.
func (f Facade) Get(
	ctx context.Context, projectID string, key models.Lookup,
) (models.View, error) {
	view, err := f.profiles.Get(ctx, projectID, key)
	if err != nil {
		return models.View{}, fmt.Errorf("models: %w", err)
	}

	return view, nil
}

// Update returns what [models.ProfileManager] says.
func (f Facade) Update(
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
func (f Facade) Delete(
	ctx context.Context, projectID string, key models.Lookup,
	profileID string, revision uint64,
) error {
	err := f.profiles.Delete(ctx, projectID, key, profileID, revision)
	if err != nil {
		return fmt.Errorf("models: %w", err)
	}

	return nil
}
