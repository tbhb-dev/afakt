// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package projects_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

func TestDefaultID(t *testing.T) {
	t.Parallel()

	parsed, err := typeid.Parse("project", projects.DefaultID)
	if err != nil || parsed != projects.DefaultID {
		t.Fatalf("typeid.Parse(%q) = %q, %v", projects.DefaultID, parsed, err)
	}
}
