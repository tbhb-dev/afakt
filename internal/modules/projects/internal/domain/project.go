// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package domain has the rule for the name of a project.
package domain

import (
	"regexp"
	"time"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const maxName = 63

var namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// New makes a project at revision one, with an ID over the time and random bytes.
func New(name string, now time.Time, random [10]byte) (projects.Project, error) {
	if len(name) > maxName || !namePattern.MatchString(name) {
		return projects.Project{}, projects.ErrInvalidName
	}

	// Neither database keeps more than microseconds.
	now = now.UTC().Truncate(time.Microsecond)

	return projects.Project{
		ID:   typeid.New(history.Project.IDPrefix(), now, random),
		Name: name, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}, nil
}
