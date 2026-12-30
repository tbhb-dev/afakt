// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// ForGateway returns what the LLM gateway gets, which models needs.
func (m *Module) ForGateway() secrets.GatewayGrants { return gatewayGrants{m} }

// ForWorkloads returns what the part of the server that runs workloads gets.
func (m *Module) ForWorkloads() secrets.WorkloadGrants { return workloadGrants{m} }

type gatewayGrants struct{ module *Module }

func (g gatewayGrants) ReadSecret(ctx context.Context, id string) (secrets.Secret, error) {
	started, err := g.module.started()
	if err != nil {
		return secrets.Secret{}, err
	}

	record, err := started.service.ReadSecret(ctx, id)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("read secret: %w", err)
	}

	return record, nil
}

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

type workloadGrants struct{ module *Module }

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
