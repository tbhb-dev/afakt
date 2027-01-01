// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package wiring

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// GatewayGrants is the module's [secrets.GatewayGrants]. Only the LLM gateway gets it.
type GatewayGrants struct{ services *Services }

// WorkloadGrants is the module's [secrets.WorkloadGrants]. Only the part of the server that
// runs workloads gets it.
type WorkloadGrants struct{ services *Services }

var (
	_ secrets.GatewayGrants  = (*GatewayGrants)(nil)
	_ secrets.WorkloadGrants = (*WorkloadGrants)(nil)
)

// NewGatewayGrants returns the [secrets.GatewayGrants] of the module, which calls its
// services.
func NewGatewayGrants(services *Services) *GatewayGrants { return &GatewayGrants{services} }

// NewWorkloadGrants returns the [secrets.WorkloadGrants] of the module, which calls its
// services.
func NewWorkloadGrants(services *Services) *WorkloadGrants { return &WorkloadGrants{services} }

// ReadSecret returns a secret's record, also a deleted one, and no value.
func (g *GatewayGrants) ReadSecret(
	ctx context.Context, secretID string,
) (secrets.Secret, error) {
	service, _, err := g.services.Get()
	if err != nil {
		return secrets.Secret{}, err
	}

	record, err := service.ReadSecret(ctx, secretID)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("read secret: %w", err)
	}

	return record, nil
}

// GetSecretsByIDs returns the records, also deleted ones, for the IDs that exist.
func (g *GatewayGrants) GetSecretsByIDs(
	ctx context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	service, _, err := g.services.Get()
	if err != nil {
		return nil, err
	}

	records, err := service.GetSecretsByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read secrets: %w", err)
	}

	return records, nil
}

// GrantForProfile grants the value of the secret that an LLM profile names.
func (g *GatewayGrants) GrantForProfile(
	ctx context.Context, secretID string,
) (secrets.Grant, error) {
	service, _, err := g.services.Get()
	if err != nil {
		return secrets.Grant{}, err
	}

	grant, err := service.GrantForProfile(ctx, secretID)
	if err != nil {
		return secrets.Grant{}, fmt.Errorf("grant for an LLM profile: %w", err)
	}

	return grant, nil
}

// Refresh renews the secret's sign-in if this version is still current and due.
func (g *GatewayGrants) Refresh(ctx context.Context, secretID string, version uint64) error {
	_, creator, err := g.services.Get()
	if err != nil {
		return err
	}

	err = creator.Refresh(ctx, secretID, version)
	if err != nil {
		return fmt.Errorf("renew sign-in: %w", err)
	}

	return nil
}

// GrantWorkload returns what [secrets.WorkloadGrants] says.
func (g *WorkloadGrants) GrantWorkload(
	ctx context.Context, projectID string, names []string,
) (map[string]secrets.Data, error) {
	service, _, err := g.services.Get()
	if err != nil {
		return nil, err
	}

	granted, err := service.GrantWorkload(ctx, projectID, names)
	if err != nil {
		return nil, fmt.Errorf("grant for a workload: %w", err)
	}

	return granted, nil
}

// GrantImagePull grants what [secrets.WorkloadGrants] says.
func (g *WorkloadGrants) GrantImagePull(
	ctx context.Context, projectID string,
) (secrets.Grant, error) {
	service, _, err := g.services.Get()
	if err != nil {
		return secrets.Grant{}, err
	}

	grant, err := service.GrantImagePull(ctx, projectID)
	if err != nil {
		return secrets.Grant{}, fmt.Errorf("grant an image pull: %w", err)
	}

	return grant, nil
}

// CheckWorkloadPlaceholder returns what [secrets.WorkloadGrants] says.
func (g *WorkloadGrants) CheckWorkloadPlaceholder(
	ctx context.Context, projectID, name string,
) error {
	_, creator, err := g.services.Get()
	if err != nil {
		return err
	}

	err = creator.CheckWorkloadPlaceholder(ctx, projectID, name)
	if err != nil {
		return fmt.Errorf("check a workload's placeholder: %w", err)
	}

	return nil
}

// WorkloadPlaceholder returns what [secrets.WorkloadGrants] says.
func (g *WorkloadGrants) WorkloadPlaceholder(kind secrets.Type) string {
	_, creator, err := g.services.Get()
	if err != nil {
		return ""
	}

	return creator.WorkloadPlaceholder(kind)
}
