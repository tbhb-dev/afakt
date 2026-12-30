// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// GatewayGrants is the module's [secrets.GatewayGrants].
type GatewayGrants struct{ module *Module }

// WorkloadGrants is the module's [secrets.WorkloadGrants].
type WorkloadGrants struct{ module *Module }

var (
	_ secrets.GatewayGrants  = GatewayGrants{module: nil}
	_ secrets.WorkloadGrants = WorkloadGrants{module: nil}
)

// ForGateway returns what the LLM gateway gets, which models needs.
func (m *Module) ForGateway() GatewayGrants { return GatewayGrants{m} }

// ForWorkloads returns what the part of the server that runs workloads gets.
func (m *Module) ForWorkloads() WorkloadGrants { return WorkloadGrants{m} }

// ReadSecret returns a secret's record, also a deleted one, and no value.
func (g GatewayGrants) ReadSecret(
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

// GrantForProfile grants the value of the secret that an LLM profile names.
func (g GatewayGrants) GrantForProfile(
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
func (g GatewayGrants) Refresh(ctx context.Context, secretID string, version uint64) error {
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
func (g WorkloadGrants) GrantWorkload(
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

// CheckWorkloadPlaceholder checks whether the named secret supports a placeholder.
func (g WorkloadGrants) CheckWorkloadPlaceholder(
	ctx context.Context,
	projectID, name string,
) error {
	started, err := g.module.started()
	if err != nil {
		return err
	}

	return started.creator.CheckWorkloadPlaceholder(ctx, projectID, name)
}

// WorkloadPlaceholder generates a substitute for the secret type through its provider.
func (g WorkloadGrants) WorkloadPlaceholder(kind secrets.Type) string {
	started, err := g.module.started()
	if err != nil {
		return ""
	}

	return started.creator.WorkloadPlaceholder(kind)
}
