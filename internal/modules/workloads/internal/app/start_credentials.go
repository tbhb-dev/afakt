// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"encoding/json/v2"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// CredentialTokens reads a named GitHub access token and supplies placeholders.
type CredentialTokens interface {
	GitHubToken(
		ctx context.Context,
		projectID, secretName string,
	) (workloads.CredentialToken, error)
	CheckGitHubPlaceholder(ctx context.Context, projectID, secretName string) error
	GitHubPlaceholder() string
}

// Credentials returns the stored spec's credentials to the run that claimed
// this reservation, while the start is still claimed and has no stop.
func (c Claims) Credentials(
	ctx context.Context,
	claim workloads.Claim,
) ([]workloads.Credential, error) {
	row, err := c.credentialRow(ctx, claim)
	if err != nil {
		return nil, err
	}

	var spec struct {
		Credentials []workloads.CredentialReference `json:"credentials"`
	}

	if json.Unmarshal([]byte(row.Spec), &spec) != nil {
		return nil, workloads.ErrCredentialsUnavailable
	}

	credentials := make([]workloads.Credential, 0, len(spec.Credentials))
	if len(spec.Credentials) == 0 {
		return credentials, nil
	}

	if c.tokens == nil {
		return nil, workloads.ErrCredentialsUnavailable
	}

	for _, ref := range spec.Credentials {
		token, err := c.tokens.GitHubToken(
			ctx,
			row.Start.ProjectID,
			ref.GitHubPersonalAccessToken.SecretName,
		)
		if err != nil || token.Reveal() == "" {
			// A provider's error can contain the secret.
			return nil, workloads.ErrCredentialsUnavailable
		}

		credential := workloads.Credential{
			Name: ref.Name, Kind: workloads.GitHubTokenKind, Token: token,
		}
		if ref.Placeholder != nil {
			value := c.tokens.GitHubPlaceholder()
			if value == "" {
				return nil, workloads.ErrCredentialsUnavailable
			}

			credential.Placeholder = &workloads.IssuedPlaceholder{
				EnvNames: ref.Placeholder.EnvNames, Value: value,
			}
		}

		credentials = append(credentials, credential)
	}

	// The secrets store is outside our transaction. Recheck in case a stop,
	// end or new worker run arrived while it answered.
	_, err = c.credentialRow(ctx, claim)
	if err != nil {
		return nil, err
	}

	return credentials, nil
}

func (c Claims) credentialRow(
	ctx context.Context, claim workloads.Claim,
) (CredentialRow, error) {
	row, err := c.store.ReadCredentials(ctx, claim)
	if err != nil {
		return CredentialRow{}, err
	}

	if domain.Hold(domain.CredentialsMessage, row.Start, row.Worker, claim) != domain.Holds {
		return CredentialRow{}, workloads.ErrClaimRefused
	}

	return row, nil
}
