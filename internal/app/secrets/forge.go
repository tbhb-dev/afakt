// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"
	"fmt"
	"slices"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// GrantPullRequests lets the forge port use the GitHub App of the project's secret with
// exactly this name, to read and open pull requests. The grant has the App's ID and key.
// An unchecked secret passes and stays unchecked, because only a call to the forge can
// check a key.
func (s *Service) GrantPullRequests(
	ctx context.Context, projectID, name string,
) (Grant, error) {
	done, err := s.wait(ctx)
	if err != nil {
		return Grant{}, err
	}
	defer done()

	err = s.lock.Held(ctx)
	if err != nil {
		return Grant{}, fmt.Errorf("grant: %w", err)
	}

	records, err := s.List(ctx) // Without the deleted ones.
	if err != nil {
		return Grant{}, fmt.Errorf("grant: %w", err)
	}

	index := slices.IndexFunc(records, func(record secret.Secret) bool {
		return record.ProjectID == projectID && record.Name == name
	})
	if index < 0 {
		return Grant{}, secret.ErrNotFound
	}

	record := records[index]

	switch {
	case record.Type != secret.GitHubApp:
		return Grant{}, ErrNotAllowed
	case record.State != secret.Ready && record.State != secret.Unchecked:
		return Grant{}, fmt.Errorf("%w: %s", ErrUnusable, record.State)
	}

	return s.grantHeld(ctx, record, secret.ForgePort, secret.PullRequests, "")
}
