// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package projects_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/projects"
)

func TestDefaults(t *testing.T) {
	t.Parallel()

	if projects.DefaultID == "" {
		t.Error("DefaultID is empty")
	}

	if errors.Is(projects.ErrInvalidName, projects.ErrNameTaken) ||
		errors.Is(projects.ErrInvalidName, projects.ErrNotFound) ||
		errors.Is(projects.ErrNameTaken, projects.ErrNotFound) {
		t.Error("project errors are not distinct")
	}
}
