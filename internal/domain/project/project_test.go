// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package project_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/project"
	"go.tbhb.dev/afakt/internal/domain/typeid"
)

func TestNew(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 2, 3, 4, 5, 6789, time.FixedZone("east", 3600))
	kept := time.Date(2026, 1, 2, 2, 4, 5, 6000, time.UTC)

	for _, name := range []string{"a", "0", "a-b-0", strings.Repeat("a", 63)} {
		got, err := project.New(name, now, [10]byte{1})
		want := project.Project{
			ID: typeid.New("project", kept, [10]byte{1}), Name: name, Revision: 1,
			CreatedAt: kept, UpdatedAt: kept,
		}

		if err != nil || got != want {
			t.Errorf("New(%q) = %+v, %v, want %+v", name, got, err, want)
		}
	}

	for _, name := range []string{"", "-a", "a-", "a--b", "A", "a_b", "a.b", strings.Repeat("a", 64)} {
		_, err := project.New(name, now, [10]byte{1})
		if !errors.Is(err, project.ErrInvalidName) {
			t.Errorf("New(%q) = %v, want ErrInvalidName", name, err)
		}
	}
}
