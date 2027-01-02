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

// ProviderStore keeps the forge providers.
type ProviderStore interface {
	// SaveProvider inserts a provider unless one has its address and external
	// ID, and returns the one that's there. It refuses another kind of forge at
	// an address.
	SaveProvider(
		ctx context.Context, provider forge.Provider, attribution Attribution,
	) (forge.Provider, error)
}

// Providers has the use cases of forge providers.
type Providers struct {
	store ProviderStore
	now   func() time.Time
}

// NewProviders returns the use cases over a store and a clock.
func NewProviders(store ProviderStore, now func() time.Time) *Providers {
	return &Providers{store: store, now: now}
}

// Save keeps a provider, as the server syncs it from the forge. It takes one
// without an ID, and returns it with the ID that afakt has for it.
func (c *Providers) Save(
	ctx context.Context, provider forge.Provider,
) (forge.Provider, error) {
	err := saveSynced(ctx, &provider, domain.NormalizeProvider, c.store.SaveProvider, c.now)
	if err != nil {
		return forge.Provider{}, fmt.Errorf("save provider: %w", err)
	}

	return provider, nil
}
