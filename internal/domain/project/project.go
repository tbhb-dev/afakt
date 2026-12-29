// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package project has the project and the rule for its name.
package project

import (
	"errors"
	"regexp"
	"time"

	"go.tbhb.dev/afakt/internal/domain/history"
	"go.tbhb.dev/afakt/internal/domain/typeid"
)

// Project is the container for everything that belongs together.
type Project struct {
	ID        string
	Name      string
	Revision  uint64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// The errors of projects.
var (
	ErrInvalidName = errors.New("invalid project name")
	ErrNameTaken   = errors.New("project name already exists")
	ErrNotFound    = errors.New("project not found")
)

const maxName = 63

// The same rule as the check of table projects.
var namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// New makes a project at revision one, with an ID over the time and random bytes.
func New(name string, now time.Time, random [10]byte) (Project, error) {
	if len(name) > maxName || !namePattern.MatchString(name) {
		return Project{}, ErrInvalidName
	}

	// Neither database keeps more than microseconds.
	now = now.UTC().Truncate(time.Microsecond)

	return Project{
		ID:   typeid.New(history.Project.IDPrefix(), now, random),
		Name: name, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}, nil
}
