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

// Credentials returns the stored spec's credentials to the latest run of the
// worker that claimed this reservation, while the instance is still claimed and
// has no stop.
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
		credential, err := c.credential(ctx, row.Instance.ProjectID, ref)
		if err != nil {
			return nil, err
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

func (c Claims) credential(
	ctx context.Context, projectID string, ref workloads.CredentialReference,
) (workloads.Credential, error) {
	var credential workloads.Credential

	token, err := c.tokens.GitHubToken(ctx, projectID, ref.GitHubPersonalAccessToken.SecretName)
	if err != nil || token.Reveal() == "" {
		// A provider's error can contain the secret.
		return credential, workloads.ErrCredentialsUnavailable
	}

	if ref.Placeholder != nil {
		value := c.tokens.GitHubPlaceholder()
		if value == "" {
			return credential, workloads.ErrCredentialsUnavailable
		}

		credential.Placeholder = &workloads.IssuedPlaceholder{
			EnvNames: ref.Placeholder.EnvNames, Value: value,
		}
	}

	credential.Name, credential.Kind, credential.Token = ref.Name, workloads.GitHubTokenKind, token

	return credential, nil
}

func (c Claims) credentialRow(
	ctx context.Context, claim workloads.Claim,
) (CredentialRow, error) {
	row, err := c.store.ReadCredentials(ctx, claim)
	if err != nil {
		return CredentialRow{}, err
	}

	if domain.Hold(domain.CredentialsMessage, row.Instance, row.Worker, claim) != domain.Holds {
		return CredentialRow{}, workloads.ErrClaimRefused
	}

	return row, nil
}
