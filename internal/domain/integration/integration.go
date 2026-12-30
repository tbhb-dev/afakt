// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package integration has a project's repositories, with the forge that each
// one comes from, and the rules for what names them.
package integration

import (
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/history"
)

// The kinds of record, as in the history and the events.
const (
	ConnectionKind   history.Kind = "forge-connection"
	InstallationKind history.Kind = "forge-installation"
	IntegrationKind  history.Kind = "integration"
	RepositoryKind   history.Kind = "repository"
)

// Forge is a forge at one address.
type Forge struct{ Kind, Address string }

// Installation is what gives afakt access to the repositories of one account at
// a forge.
type Installation struct {
	ID, ConnectionID    string
	Forge               Forge
	ExternalID, Account string // The account that owns it at the forge.
}

// Repository is a repository of a project.
type Repository struct {
	ID, ProjectID, IntegrationID string
	Revision                     uint64
	Installation                 Installation
	ExternalID, Name, Address    string
	DefaultBranch                string // Empty until the first read.
	CreatedAt, UpdatedAt         time.Time
}

// The errors of repositories.
var (
	ErrInvalid  = errors.New("invalid repository")
	ErrNotFound = errors.New("repository not found")
)

func invalid(field string) error { return fmt.Errorf("%w: %s", ErrInvalid, field) }
