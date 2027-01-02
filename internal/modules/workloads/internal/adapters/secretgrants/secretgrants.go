// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package secretgrants reads the tokens of a workload's credentials, and the one that
// pulls afakt's private image, through what the module of secrets grants to workloads.
package secretgrants

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

var (
	_ app.CredentialTokens = Tokens{grants: nil}
	_ app.Secrets          = Tokens{grants: nil}
)

// Tokens are the GitHub tokens that secrets grants to workloads.
type Tokens struct{ grants secrets.WorkloadGrants }

// New returns the tokens of grants.
func New(grants secrets.WorkloadGrants) Tokens { return Tokens{grants: grants} }

// GitHubToken reads the token of the project's secret with this name. The grant refuses
// a secret of any other type than a GitHub token.
func (t Tokens) GitHubToken(
	ctx context.Context, projectID, secretName string,
) (workloads.CredentialToken, error) {
	granted, err := t.grants.GrantWorkload(ctx, projectID, []string{secretName})
	if err != nil {
		return workloads.CredentialToken{}, fmt.Errorf("read a GitHub token: %w", err)
	}

	return workloads.NewCredentialToken(
		granted[secretName].Text(secrets.GitHubToken.Field()),
	), nil
}

// GrantImagePull grants one pull of afakt's private image. Its errors have only fixed words,
// because a worker and a person can get them.
func (t Tokens) GrantImagePull(ctx context.Context, projectID string) (app.ImageToken, error) {
	grant, err := t.grants.GrantImagePull(ctx, projectID)

	switch {
	case err == nil:
		return app.NewImageToken(grant.Value()), nil
	case ctx.Err() != nil:
		return app.ImageToken{}, errors.Join(ctx.Err())
	case errors.Is(err, secrets.ErrNoImageToken):
		return app.ImageToken{}, &workloads.ImageError{Kind: workloads.ErrNoImageToken, Reason: ""}
	default:
		return app.ImageToken{}, &workloads.ImageError{
			Kind: workloads.ErrImagePull, Reason: "the server can't read its packages token",
		}
	}
}

// CheckGitHubPlaceholder checks the named secret without granting its token.
func (t Tokens) CheckGitHubPlaceholder(ctx context.Context, projectID, secretName string) error {
	err := t.grants.CheckWorkloadPlaceholder(ctx, projectID, secretName)
	switch {
	case errors.Is(err, secrets.ErrNotAllowed), errors.Is(err, secrets.ErrNotFound),
		errors.Is(err, secrets.ErrInvalidName):
		return workloads.ErrInvalidWorkload
	case err != nil:
		return workloads.ErrCredentialsUnavailable
	default:
		return nil
	}
}

// GitHubPlaceholder makes a fresh substitute for a GitHub token.
func (t Tokens) GitHubPlaceholder() string { return t.grants.WorkloadPlaceholder(secrets.GitHubToken) }
