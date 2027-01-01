// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/forge/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/platform/database"
)

type noProjects struct{}

func (noProjects) Project(context.Context, string) (projects.Project, error) {
	return projects.Project{}, projects.ErrNotFound
}

func TestNew(t *testing.T) {
	t.Parallel()

	// New only keeps the handle, so it needs no open database.
	handle := new(database.DB).For("forge")

	module, err := afaktserver.New(afaktserver.Deps{DB: handle, Projects: noProjects{}})
	if err != nil || module == nil {
		t.Errorf("New = %v, %v", module, err)
	}
}
