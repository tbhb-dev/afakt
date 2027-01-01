// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstest

import (
	"context"
	"sync"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// WorkloadGrants is a secrets.WorkloadGrants in memory, for the tests of its caller.
type WorkloadGrants struct {
	mu      sync.Mutex
	tokens  map[[2]string]string // By project and name.
	images  map[string]string    // The packages token of a project.
	failure error
}

var _ secrets.WorkloadGrants = (*WorkloadGrants)(nil)

// NewWorkloadGrants returns grants of no secrets.
func NewWorkloadGrants() *WorkloadGrants {
	return &WorkloadGrants{
		mu: sync.Mutex{}, tokens: map[[2]string]string{}, images: map[string]string{}, failure: nil,
	}
}

// Add gives the project a secret of type github-token.
func (g *WorkloadGrants) Add(projectID, name, token string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.tokens[[2]string{projectID, name}] = token
}

// AddImageToken gives the project a token that pulls afakt's private image.
func (g *WorkloadGrants) AddImageToken(projectID, token string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.images[projectID] = token
}

// Fail makes every later call fail with err, such as secrets.ErrNotAllowed. Nil ends that.
func (g *WorkloadGrants) Fail(err error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.failure = err
}

// GrantWorkload returns the data of the named secrets, or secrets.ErrNotFound.
func (g *WorkloadGrants) GrantWorkload(
	_ context.Context, projectID string, names []string,
) (map[string]secrets.Data, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.failure != nil {
		return nil, g.failure
	}

	granted := make(map[string]secrets.Data, len(names))

	for _, name := range names {
		token, found := g.tokens[[2]string{projectID, name}]
		if !found {
			return nil, secrets.ErrNotFound
		}

		granted[name] = secrets.TextData(secrets.GitHubToken.Field(), token)
	}

	return granted, nil
}

// GrantImagePull grants the project's packages token, or secrets.ErrNoImageToken.
func (g *WorkloadGrants) GrantImagePull(
	_ context.Context, projectID string,
) (secrets.Grant, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	token, found := g.images[projectID]

	switch {
	case g.failure != nil:
		return secrets.Grant{}, g.failure
	case !found:
		return secrets.Grant{}, secrets.ErrNoImageToken
	}

	return secrets.NewGrant("grant", "secret", 1, []byte(token)), nil
}

// CheckWorkloadPlaceholder checks the fixture's metadata.
func (g *WorkloadGrants) CheckWorkloadPlaceholder(_ context.Context, projectID, name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.failure != nil {
		return g.failure
	}

	if _, found := g.tokens[[2]string{projectID, name}]; !found {
		return secrets.ErrNotFound
	}

	return nil
}

// WorkloadPlaceholder returns the fixture's generated substitute.
func (*WorkloadGrants) WorkloadPlaceholder(kind secrets.Type) string {
	if kind == secrets.GitHubToken {
		return "ghp_fixture"
	}

	return ""
}
