// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// facade is the module's [secrets.Manager].
type facade struct{ module *Module }

var _ secrets.Manager = facade{module: nil}

// Facade returns what the server's API gets.
//
//nolint:ireturn // RFC 0018 lets the package export only Module, so this hands out the root package's interface.
func (m *Module) Facade() secrets.Manager { return facade{m} }

// List returns what [secrets.Manager] says.
func (f facade) List(ctx context.Context) ([]secrets.Secret, error) {
	started, err := f.module.started()
	if err != nil {
		return nil, err
	}

	records, err := started.service.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}

	return records, nil
}

// View returns what [secrets.Manager] says.
func (f facade) View(ctx context.Context, secretID string) (secrets.Secret, error) {
	started, err := f.module.started()
	if err != nil {
		return secrets.Secret{}, err
	}

	record, err := started.service.View(ctx, secretID)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("view secret: %w", err)
	}

	return record, nil
}

// Prepare returns what [secrets.Manager] says.
func (f facade) Prepare(
	ctx context.Context, record secrets.Secret, skipCheck bool,
) (string, error) {
	started, err := f.module.started()
	if err != nil {
		return "", err
	}

	tool, err := started.creator.Prepare(ctx, record, skipCheck)
	if err != nil {
		return "", fmt.Errorf("prepare secret: %w", err)
	}

	return tool, nil
}

// Create returns what [secrets.Manager] says.
func (f facade) Create(
	ctx context.Context, request secrets.NewSecret,
) (secrets.Secret, error) {
	started, err := f.module.started()
	if err != nil {
		return secrets.Secret{}, err
	}

	record, err := started.creator.Create(ctx, request)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	return record, nil
}
