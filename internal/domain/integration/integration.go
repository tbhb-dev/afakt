// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package integration has a project's repositories, with the forge that each
// one comes from, and the rules for what names them.
package integration

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/domain/history"
	"go.tbhb.dev/afakt/internal/domain/typeid"
)

// The kinds of record, as in the history and the events.
const (
	ConnectionKind   history.Kind = "forge-connection"
	InstallationKind history.Kind = "forge-installation"
	IntegrationKind  history.Kind = "integration"
	RepositoryKind   history.Kind = "repository"
)

// NewID makes the ID of a new record over the time and random bytes.
func NewID(kind history.Kind, now time.Time, random [10]byte) string {
	return typeid.New(kind.IDPrefix(), now, random)
}

// Forge is a forge at one address.
type Forge struct{ Kind, Address string }

// Installation is what gives afakt access to the repositories of one account at
// a forge.
type Installation struct {
	ID, ConnectionID    string
	Forge               Forge
	ExternalID, Account string // The account that owns it at the forge.
}

// NewRepository is a repository that a project is about to get.
type NewRepository struct {
	Installation              Installation // Without its two IDs.
	ExternalID, Name, Address string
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
	ErrInvalid         = errors.New("invalid repository")
	ErrRepositoryTaken = errors.New("a project already has the repository")
	ErrNotFound        = errors.New("repository not found")
)

// TakenError says whether the project that asked is the one that has the
// repository. It names no project.
type TakenError struct{ SameProject bool }

// Error implements error.
func (TakenError) Error() string { return ErrRepositoryTaken.Error() }

// Unwrap makes a TakenError an ErrRepositoryTaken.
func (TakenError) Unwrap() error { return ErrRepositoryTaken }

// The limits, in bytes.
const maxKind, maxExternalID, maxName, maxAddress = 63, 64, 255, 2048

var kindPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Normalize checks a new repository, and returns it with the forge's address in
// its one spelling, also at the start of the repository's address. Its error
// names the first wrong field, and never has a value.
func (n NewRepository) Normalize() (NewRepository, error) {
	forge := n.Installation.Forge

	address, err := ParseAddress(forge.Address)
	if err != nil {
		return NewRepository{}, err
	}

	repository, repositoryOK := rebase(n.Address, address)

	for _, part := range []struct {
		what  string
		valid bool
	}{
		{"installation IDs", n.Installation.ID == "" && n.Installation.ConnectionID == ""},
		{"forge kind", len(forge.Kind) <= maxKind && kindPattern.MatchString(forge.Kind)},
		{"installation's external ID", isExternalID(n.Installation.ExternalID)},
		{"account", isName(n.Installation.Account)},
		{"external ID", isExternalID(n.ExternalID)},
		{"name", isName(n.Name)},
		{"address", repositoryOK && len(repository) <= maxAddress && isPrintable(repository)},
	} {
		if !part.valid {
			return NewRepository{}, invalid(part.what)
		}
	}

	n.Installation.Forge.Address, n.Address = address, repository

	return n, nil
}

func invalid(field string) error { return fmt.Errorf("%w: %s", ErrInvalid, field) }

// rebase puts the forge's address at the start of a repository's address, if
// the repository is at that forge, however its address spells it.
func rebase(repository, forge string) (string, bool) {
	scheme, rest, _ := strings.Cut(repository, "://")
	host, path, _ := strings.Cut(rest, "/")
	origin, err := ParseAddress(scheme + "://" + host)

	return forge + "/" + path, err == nil && origin == forge && path != ""
}

// isExternalID accepts an ID that a forge gave. A number with a leading zero
// would be a second ID for one record.
func isExternalID(value string) bool {
	number := value != "" && strings.Trim(value, "0123456789") == ""

	return value != "" && len(value) <= maxExternalID && isPrintable(value) &&
		!strings.Contains(value, "/") && (!number || value[0] != '0')
}

func isName(value string) bool {
	return value != "" && len(value) <= maxName && utf8.ValidString(value) &&
		!strings.ContainsFunc(value, unicode.IsControl)
}

func isPrintable(value string) bool {
	return !strings.ContainsFunc(value, func(r rune) bool { return r < ' ' || r > '~' })
}
