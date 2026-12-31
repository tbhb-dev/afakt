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

	for name, test := range map[string]struct {
		deps afaktserver.Deps
		ok   bool
	}{
		"complete":         {afaktserver.Deps{DB: handle, Projects: noProjects{}}, true},
		"without database": {afaktserver.Deps{DB: nil, Projects: noProjects{}}, false},
		"without projects": {afaktserver.Deps{DB: handle, Projects: nil}, false},
	} {
		module, err := afaktserver.New(test.deps)
		if (err == nil) != test.ok || (module != nil) != test.ok {
			t.Errorf("%s: New = %v, %v, want success %t", name, module, err, test.ok)
		}
	}
}
