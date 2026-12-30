// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// gatewayGrants implements [secrets.GatewayGrants].
type gatewayGrants struct{ module *Module }

// workloadGrants implements [secrets.WorkloadGrants].
type workloadGrants struct{ module *Module }

var (
	_ secrets.GatewayGrants  = gatewayGrants{module: nil}
	_ secrets.WorkloadGrants = workloadGrants{module: nil}
)

// ForGateway returns what the LLM gateway gets, which models needs.
//
//nolint:ireturn // RFC 0018 lets the package export only Module, so this hands out the root package's interface.
func (m *Module) ForGateway() secrets.GatewayGrants { return gatewayGrants{m} }

// ForWorkloads returns what the part of the server that runs workloads gets.
//
//nolint:ireturn // RFC 0018 lets the package export only Module, so this hands out the root package's interface.
func (m *Module) ForWorkloads() secrets.WorkloadGrants { return workloadGrants{m} }

// ReadSecret returns a secret's record, also a deleted one, and no value.
func (g gatewayGrants) ReadSecret(
	ctx context.Context, secretID string,
) (secrets.Secret, error) {
	started, err := g.module.started()
	if err != nil {
		return secrets.Secret{}, err
	}

	record, err := started.service.ReadSecret(ctx, secretID)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("read secret: %w", err)
	}

	return record, nil
}

// GetSecretsByIDs returns the records, also deleted ones, for the IDs that exist.
func (g gatewayGrants) GetSecretsByIDs(
	ctx context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	started, err := g.module.started()
	if err != nil {
		return nil, err
	}

	records, err := started.service.GetSecretsByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read secrets: %w", err)
	}

	return records, nil
}

// GrantForProfile grants the value of the secret that an LLM profile names.
func (g gatewayGrants) GrantForProfile(
	ctx context.Context, secretID string,
) (secrets.Grant, error) {
	started, err := g.module.started()
	if err != nil {
		return secrets.Grant{}, err
	}

	grant, err := started.service.GrantForProfile(ctx, secretID)
	if err != nil {
		return secrets.Grant{}, fmt.Errorf("grant for an LLM profile: %w", err)
	}

	return grant, nil
}

// Refresh renews the secret's sign-in if this version is still current and due.
func (g gatewayGrants) Refresh(ctx context.Context, secretID string, version uint64) error {
	started, err := g.module.started()
	if err != nil {
		return err
	}

	err = started.creator.Refresh(ctx, secretID, version)
	if err != nil {
		return fmt.Errorf("renew sign-in: %w", err)
	}

	return nil
}

// GrantWorkload returns what [secrets.WorkloadGrants] says.
func (g workloadGrants) GrantWorkload(
	ctx context.Context, projectID string, names []string,
) (map[string]secrets.Data, error) {
	started, err := g.module.started()
	if err != nil {
		return nil, err
	}

	granted, err := started.service.GrantWorkload(ctx, projectID, names)
	if err != nil {
		return nil, fmt.Errorf("grant for a workload: %w", err)
	}

	return granted, nil
}
