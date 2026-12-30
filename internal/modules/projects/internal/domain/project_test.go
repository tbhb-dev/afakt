// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/modules/projects/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

func TestNew(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 2, 3, 4, 5, 6789, time.FixedZone("east", 3600))
	kept := time.Date(2026, 1, 2, 2, 4, 5, 6000, time.UTC)

	for _, name := range []string{"a", "0", "a-b-0", strings.Repeat("a", 63)} {
		got, err := domain.New(name, now, [10]byte{1})
		want := projects.Project{
			ID: typeid.New("project", kept, [10]byte{1}), Name: name, Revision: 1,
			CreatedAt: kept, UpdatedAt: kept,
		}

		if err != nil || got != want {
			t.Errorf("New(%q) = %+v, %v, want %+v", name, got, err, want)
		}
	}

	for _, name := range []string{"", "-a", "a-", "a--b", "A", "a_b", "a.b", strings.Repeat("a", 64)} {
		_, err := domain.New(name, now, [10]byte{1})
		if !errors.Is(err, projects.ErrInvalidName) {
			t.Errorf("New(%q) = %v, want ErrInvalidName", name, err)
		}
	}
}

// valid says the rule for a name without its expression: at most 63 bytes, in parts of
// lowercase letters and digits with one hyphen between them.
func valid(name string) bool {
	const allowed = "abcdefghijklmnopqrstuvwxyz0123456789"

	parts := strings.Split(name, "-")

	return len(name) <= 63 && !slices.ContainsFunc(parts, func(part string) bool {
		return part == "" || strings.Trim(part, allowed) != ""
	})
}

func TestNewTakesTheNamesOfTheRule(t *testing.T) {
	t.Parallel()

	// Some of any characters, and some that have the form, also over the length.
	names := rapid.OneOf(
		rapid.StringOfN(rapid.SampledFrom([]rune("az09-AZ_. \n\x00é")), 0, 70, -1),
		rapid.StringMatching(`[a-z0-9]{1,12}(-[a-z0-9]{1,12}){0,8}`),
		rapid.String(),
	)

	rapid.Check(t, func(trial *rapid.T) {
		name := names.Draw(trial, "name")

		got, err := domain.New(name, time.Unix(1, 0), [10]byte{1})

		var none projects.Project

		switch {
		case valid(name) && (err != nil || got.Name != name):
			trial.Fatalf("New(%q) = %+v, %v, want a project", name, got, err)
		case !valid(name) && (!errors.Is(err, projects.ErrInvalidName) || got != none):
			trial.Fatalf("New(%q) = %+v, %v, want ErrInvalidName", name, got, err)
		}
	})
}

func TestDefault(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 2, 3, 4, 5, 6789, time.FixedZone("east", 3600))
	kept := time.Date(2026, 1, 2, 2, 4, 5, 6000, time.UTC)
	want := projects.Project{
		ID: projects.DefaultID, Name: "default", Revision: 1, CreatedAt: kept, UpdatedAt: kept,
	}

	if got := domain.Default(now); got != want {
		t.Errorf("Default() = %+v, want %+v", got, want)
	}
}

func TestRename(t *testing.T) {
	t.Parallel()

	before := domain.Default(time.Unix(1, 0))
	now := time.Date(2026, 1, 2, 3, 4, 5, 6789, time.FixedZone("east", 3600))
	renamed := before
	renamed.Name, renamed.Revision = "other", 2
	renamed.UpdatedAt = time.Date(2026, 1, 2, 2, 4, 5, 6000, time.UTC)

	for _, test := range []struct {
		name    string
		want    projects.Project
		refused error
	}{
		{"other", renamed, nil},
		{"default", before, nil},
		{"Other", before, projects.ErrInvalidName},
		{strings.Repeat("a", 64), before, projects.ErrInvalidName},
	} {
		got, err := domain.Rename(before, test.name, now)
		if got != test.want || !errors.Is(err, test.refused) {
			t.Errorf("Rename(%q) = %+v, %v, want %+v", test.name, got, err, test.want)
		}
	}
}
