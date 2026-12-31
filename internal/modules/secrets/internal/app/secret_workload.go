// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"slices"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
)

// GrantWorkload hands out what [secrets.WorkloadGrants] says. It reads no value before
// every name has passed. It writes no audit entry yet, unlike the other grants.
func (s *Service) GrantWorkload(
	ctx context.Context, projectID string, names []string,
) (map[string]secrets.Data, error) {
	done, err := s.wait(ctx)
	if err != nil {
		return nil, err
	}
	defer done()

	err = s.lock.Held(ctx)
	if err != nil {
		return nil, fmt.Errorf("grant: %w", err)
	}

	records, err := s.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("grant: %w", err)
	}

	chosen := make([]secrets.Secret, 0, len(names))

	for _, name := range names {
		record, err := forWorkload(records, projectID, name)
		if err != nil {
			return nil, err
		}

		chosen = append(chosen, record)
	}

	granted := make(map[string]secrets.Data, len(chosen))

	for _, record := range chosen {
		data, err := s.openHeld(ctx, record)
		if err != nil {
			return nil, fmt.Errorf("grant secret %q: %w", record.Name, err)
		}

		granted[record.Name] = data
	}

	// The last thing before the values leave, because a prompt can take long.
	err = s.lock.Held(ctx)
	if err != nil {
		return nil, fmt.Errorf("grant: %w", err)
	}

	return granted, nil
}

// forWorkload finds the project's secret with a name among the records, if a workload's
// proxy can have its value.
func forWorkload(records []secrets.Secret, projectID, name string) (secrets.Secret, error) {
	record, err := namedWorkloadSecret(records, projectID, name)
	if err != nil {
		return secrets.Secret{}, err
	}

	err = domain.CheckForWorkload(record)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("grant secret %q: %w", name, err)
	}

	return record, nil
}

func namedWorkloadSecret(records []secrets.Secret, projectID, name string) (secrets.Secret, error) {
	// An error names only what has the form of a name, because a person can paste a token.
	err := domain.CheckName(name)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("grant: %w", err)
	}

	index := slices.IndexFunc(records, func(record secrets.Secret) bool {
		return record.ProjectID == projectID && record.Name == name
	})
	if index < 0 {
		return secrets.Secret{}, fmt.Errorf("grant secret %q: %w", name, secrets.ErrNotFound)
	}

	return records[index], nil
}

// CheckWorkloadPlaceholder checks metadata and provider support, without reading a value.
func (c *Creator) CheckWorkloadPlaceholder(ctx context.Context, projectID, name string) error {
	records, err := c.service.List(ctx)
	if err != nil {
		return fmt.Errorf("list secrets for a workload placeholder: %w", err)
	}

	record, err := namedWorkloadSecret(records, projectID, name)
	if err != nil {
		return err
	}

	_, supported := c.providers[record.Type].(Placeholderer)
	if record.Type != secrets.GitHubToken || !supported {
		return secrets.ErrNotAllowed
	}

	return nil
}

// WorkloadPlaceholder makes a substitute through the registered provider.
func (c *Creator) WorkloadPlaceholder(kind secrets.Type) string {
	provider, supported := c.providers[kind].(Placeholderer)
	if !supported {
		return ""
	}

	return provider.Placeholder()
}
