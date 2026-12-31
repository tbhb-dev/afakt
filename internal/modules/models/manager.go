// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package models

import "context"

// ProfileManager is what the server's API does with LLM profiles. Only Get reads the value of
// a secret, and no method returns one.
type ProfileManager interface {
	// Create stores a profile of a provider for a secret of the project.
	Create(ctx context.Context, projectID, provider, name, secretID string) (View, error)
	// List returns the project's profiles, newest first. An empty secretID means all.
	List(ctx context.Context, projectID, secretID string) ([]View, error)
	// Get returns the profile, and loads its secret unless memory has it, which can wait for
	// a person at a prompt. A failed load is a state of the profile, and no error.
	Get(ctx context.Context, projectID string, key Lookup) (View, error)
	// Update points the profile to another secret. It fails with [ErrStale] unless the
	// profile still has this ID and revision.
	Update(ctx context.Context, projectID string, key Lookup,
		profileID string, revision uint64, secretID string) (View, error)
	// Delete removes the profile. It fails with [ErrStale] as Update does.
	Delete(ctx context.Context, projectID string, key Lookup,
		profileID string, revision uint64) error
}
