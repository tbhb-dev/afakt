// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package domain has the rules for a project and its name.
package domain

import (
	"regexp"
	"time"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const maxName, defaultName = 63, "default"

var namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// New makes a project at revision one, with an ID over the time and random bytes.
func New(name string, now time.Time, random [10]byte) (projects.Project, error) {
	err := checkName(name)
	if err != nil {
		return projects.Project{}, err
	}

	now = stored(now)

	return projects.Project{
		ID:   typeid.New(history.Project.IDPrefix(), now, random),
		Name: name, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// Default makes the project that every database has, at revision one.
func Default(now time.Time) projects.Project {
	now = stored(now)

	return projects.Project{
		ID: projects.DefaultID, Name: defaultName, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
}

// Rename returns the project under a name, at its next revision. A project that has the
// name already comes back as it is.
func Rename(project projects.Project, name string, now time.Time) (projects.Project, error) {
	err := checkName(name)
	if err != nil || project.Name == name {
		return project, err
	}

	project.Name, project.Revision, project.UpdatedAt = name, project.Revision+1, stored(now)

	return project, nil
}

func checkName(name string) error {
	if len(name) > maxName || !namePattern.MatchString(name) {
		return projects.ErrInvalidName
	}

	return nil
}

// stored is a time as both databases keep it, which is to the microsecond.
func stored(instant time.Time) time.Time { return instant.UTC().Truncate(time.Microsecond) }
