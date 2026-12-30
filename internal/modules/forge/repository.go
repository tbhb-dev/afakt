// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package forge

import (
	"time"

	"go.tbhb.dev/afakt/internal/platform/history"
)

// RepositoryKind is the kind of a repository in the history and the events.
const RepositoryKind history.Kind = "repository"

// NewRepository is a repository that a project is about to get, through an
// installation that afakt knows already.
type NewRepository struct {
	ForgeAddress           string
	InstallationExternalID string // The installation's ID at the forge.
	ExternalID             string // The repository's ID at the forge.
	Name                   string
	Address                string
}

// Repository is a repository of a project.
type Repository struct {
	ID            string
	ProjectID     string
	IntegrationID string
	Revision      uint64
	Connection    Connection
	Installation  Installation
	ExternalID    string
	Name          string
	Address       string
	DefaultBranch string // Empty until the first read.
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
