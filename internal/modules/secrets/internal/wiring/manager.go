// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package wiring is what the server gets from the module of secrets: one type for each
// grant and for the manager, so that each holder gets only the methods it's given.
package wiring

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// Manager is the module's [secrets.Manager].
type Manager struct{ services *Services }

var _ secrets.Manager = (*Manager)(nil)

// NewManager returns the [secrets.Manager] of the module, which calls its services.
func NewManager(services *Services) *Manager { return &Manager{services} }

// List returns what [secrets.Manager] says.
func (m *Manager) List(ctx context.Context) ([]secrets.Secret, error) {
	service, _, err := m.services.Get()
	if err != nil {
		return nil, err
	}

	records, err := service.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}

	return records, nil
}

// View returns what [secrets.Manager] says.
func (m *Manager) View(ctx context.Context, secretID string) (secrets.Secret, error) {
	service, _, err := m.services.Get()
	if err != nil {
		return secrets.Secret{}, err
	}

	record, err := service.View(ctx, secretID)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("view secret: %w", err)
	}

	return record, nil
}

// Prepare returns what [secrets.Manager] says.
func (m *Manager) Prepare(
	ctx context.Context, record secrets.Secret, skipCheck bool,
) (string, error) {
	_, creator, err := m.services.Get()
	if err != nil {
		return "", err
	}

	tool, err := creator.Prepare(ctx, record, skipCheck)
	if err != nil {
		return "", fmt.Errorf("prepare secret: %w", err)
	}

	return tool, nil
}

// Create returns what [secrets.Manager] says.
func (m *Manager) Create(
	ctx context.Context, request secrets.NewSecret,
) (secrets.Secret, error) {
	_, creator, err := m.services.Get()
	if err != nil {
		return secrets.Secret{}, err
	}

	record, err := creator.Create(ctx, request)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	return record, nil
}
