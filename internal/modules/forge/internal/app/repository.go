// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// Projects is what forge asks of the module projects.
type Projects interface {
	// Project reads a project by name or ID.
	Project(ctx context.Context, ref string) (projects.Project, error)
}

// RepositoryStore keeps the repositories and the integrations that they come
// through.
type RepositoryStore interface {
	// InTx runs work in one transaction, which the other writes need.
	InTx(ctx context.Context, work func(context.Context) error) error
	// LockConnection reads the connection that the forge at this address knows
	// by this ID, of any of its providers. No save changes it until the
	// transaction ends. Without one, it returns forge.ErrConnectionUnknown, and
	// with more than one, forge.ErrInvalid.
	LockConnection(
		ctx context.Context, forgeAddress, externalID string,
	) (forge.Connection, error)
	// AddIntegration returns the integration of a project and a connection,
	// which it inserts if there's none.
	AddIntegration(
		ctx context.Context, projectID string, connection forge.Connection, attribution Attribution,
	) (forge.Integration, error)
	// AddRepository inserts a repository of an integration. If a project has it
	// already, it returns a forge.TakenError.
	AddRepository(
		ctx context.Context, integration forge.Integration, wanted forge.NewRepository, attribution Attribution,
	) error
	// FindRepository reads by the forge's address, in its one spelling.
	FindRepository(ctx context.Context, forgeAddress, externalID string) (forge.Repository, error)
}

// Repositories has the use cases of repositories.
type Repositories struct {
	store    RepositoryStore
	projects Projects
	now      func() time.Time
}

// NewRepositories returns the use cases over a store, the projects, and a clock.
func NewRepositories(
	store RepositoryStore, projects Projects, now func() time.Time,
) *Repositories {
	return &Repositories{store: store, projects: projects, now: now}
}

// Add adds a repository to a project, with the project's integration with the
// connection if it isn't there yet. A refused add leaves nothing.
func (r *Repositories) Add(
	ctx context.Context, projectRef string, newRepository forge.NewRepository,
) (forge.Repository, error) {
	wanted, err := domain.NormalizeRepository(newRepository)
	if err != nil {
		return forge.Repository{}, fmt.Errorf("add repository: %w", err)
	}

	// Ask before opening the transaction, which only covers forge.
	project, err := r.projects.Project(ctx, projectRef)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return forge.Repository{}, fmt.Errorf("add repository: %w", forge.ErrProjectNotFound)
	case err != nil:
		return forge.Repository{}, fmt.Errorf("add repository: find project: %w", err)
	}

	var repository forge.Repository

	// The history has the operator, who is the only one to add a repository.
	change := newAttribution(r.now, history.Operator)

	err = r.store.InTx(ctx, func(ctx context.Context) error {
		repository, err = r.add(ctx, project.ID, wanted, change)

		return err
	})
	if err != nil {
		return forge.Repository{}, fmt.Errorf("add repository: %w", err)
	}

	return repository, nil
}

// Find reads the repository that the forge at this address knows by this ID,
// however the address is spelled.
func (r *Repositories) Find(
	ctx context.Context, forgeAddress, externalID string,
) (forge.Repository, error) {
	address, err := domain.ParseAddress(forgeAddress)
	if err != nil {
		return forge.Repository{}, fmt.Errorf("find repository: %w", err)
	}

	repository, err := r.store.FindRepository(ctx, address, externalID)
	if err != nil {
		return forge.Repository{}, fmt.Errorf("find repository: %w", err)
	}

	return repository, nil
}

// add runs inside the transaction. The integration comes before the repository
// in every add, so that two adds don't wait for each other.
func (r *Repositories) add(
	ctx context.Context, projectID string, wanted forge.NewRepository, change Attribution,
) (forge.Repository, error) {
	connection, err := r.store.LockConnection(
		ctx, wanted.ForgeAddress, wanted.ConnectionExternalID,
	)
	if err != nil {
		return forge.Repository{}, err
	}

	err = domain.CheckConnection(connection)
	if err != nil {
		return forge.Repository{}, err
	}

	integration, err := r.store.AddIntegration(ctx, projectID, connection, change)
	if err != nil {
		return forge.Repository{}, err
	}

	err = r.store.AddRepository(ctx, integration, wanted, change)
	if err != nil {
		return forge.Repository{}, err
	}

	return r.store.FindRepository(ctx, wanted.ForgeAddress, wanted.ExternalID)
}
