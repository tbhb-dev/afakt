// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

const (
	project = "p1"
	held    = "work" // The name of a token that a workload can have.
)

// named creates a secret of the project.
func (fix fixture) named(
	t *testing.T, projectID, name string, kind secrets.Type, value string,
) secrets.Secret {
	t.Helper()

	var record secrets.Secret

	record.ProjectID, record.Name, record.Type = projectID, name, kind

	record, err := fix.service.Create(t.Context(), "user", record, dataOf(kind, value))
	if err != nil {
		t.Fatal(err)
	}

	return record
}

func TestGrantWorkload(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	fix.named(t, project, held, secrets.GitHubToken, madeUpValue)
	checked := fix.named(t, project, "checked", secrets.GitHubToken, "made-up-checked")
	checked.State = secrets.Ready
	fix.database.records[checked.ID] = checked
	// Neither of these is the project's.
	fix.named(t, "p2", held, secrets.GitHubToken, "made-up-of-another-project")
	fix.named(t, project, "other", secrets.ClaudeCodeOAuthToken, "made-up-other")

	entries := len(fix.database.entries)

	// Two entries of a workload can name one secret.
	granted, err := fix.service.GrantWorkload(t.Context(), project,
		[]string{held, "checked", held})
	if err != nil {
		t.Fatal(err)
	}

	if len(granted) != 2 || granted[held].Text("token") != madeUpValue ||
		granted["checked"].Text("token") != "made-up-checked" {
		t.Errorf("granted %d secrets, or the wrong values", len(granted))
	}

	// The record of a grant waits for the module audit to have a place for the workload.
	if len(fix.database.entries) != entries {
		t.Errorf("entries %+v", fix.database.entries[entries:])
	}

	fix.check(t, 4, granted, fmt.Sprintf("%s %v %#v", granted, granted, granted))
}

func TestGrantWorkloadWithoutNames(t *testing.T) {
	t.Parallel()

	granted, err := newFixture().service.GrantWorkload(t.Context(), project, nil)
	if err != nil || len(granted) != 0 {
		t.Errorf("GrantWorkload() = %v, %v", granted, err)
	}
}

// The store would answer with another error if the service reached it for any name.
func TestGrantWorkloadRefusesBeforeItReads(t *testing.T) {
	t.Parallel()

	const pasted = "ghp_MADEUPpastedAsAName"

	fix := newFixture()
	fix.named(t, project, held, secrets.GitHubToken, madeUpValue)
	fix.named(t, "p2", "theirs", secrets.GitHubToken, "made-up-theirs")

	deleted := fix.named(t, project, "deleted", secrets.GitHubToken, "made-up-deleted")
	broken := fix.named(t, project, "broken", secrets.GitHubToken, "made-up-broken")

	deleted.State, broken.State = secrets.Deleted, secrets.NeedsRotation
	fix.database.records[deleted.ID], fix.database.records[broken.ID] = deleted, broken

	refused := map[string]error{
		"nobody": secrets.ErrNotFound, "theirs": secrets.ErrNotFound,
		"deleted": secrets.ErrNotFound, "broken": secrets.ErrUnusable,
		"": secrets.ErrInvalidName, pasted: secrets.ErrInvalidName,
	}

	// No other type ever leaves this way.
	for _, kind := range secrets.Types() {
		if kind != secrets.GitHubToken {
			fix.named(t, project, string(kind), kind, "made-up-"+string(kind))
			refused[string(kind)] = secrets.ErrNotAllowed
		}
	}

	fix.values.Fail(secrets.ErrSecretStoreLocked)

	for name, want := range refused {
		granted, err := fix.service.GrantWorkload(t.Context(), project, []string{held, name})
		if !errors.Is(err, want) || granted != nil || strings.Contains(err.Error(), pasted) {
			t.Errorf("%q: %v, %v, want %v", name, granted, err, want)
		}
	}
}

func TestGrantWorkloadFails(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		breaks func(fixture)
		want   error
	}{
		"a lost lock": {
			func(fix fixture) { fix.lock.err = ownership.ErrServerLockLost },
			ownership.ErrServerLockLost,
		},
		"the lock goes while the store answers": {
			func(fix fixture) { fix.lock.after = fix.lock.calls + 1 },
			ownership.ErrServerLockLost,
		},
		"locked store": {
			func(fix fixture) { fix.values.Fail(secrets.ErrSecretStoreLocked) },
			secrets.ErrSecretStoreLocked,
		},
		"the second read fails": {
			func(fix fixture) { fix.values.FailAfter(1, secrets.ErrSecretStoreDenied) },
			secrets.ErrSecretStoreDenied,
		},
	} {
		fix := newFixture()
		fix.named(t, project, "one", secrets.GitHubToken, madeUpValue)
		fix.named(t, project, "two", secrets.GitHubToken, "made-up-two")
		test.breaks(fix)

		granted, err := fix.service.GrantWorkload(t.Context(), project, []string{"one", "two"})
		if !errors.Is(err, test.want) || granted != nil {
			t.Errorf("%s: %v, %v", name, granted, err)
		}
	}
}

// An item that doesn't fit the type's schema counts as missing, as for every grant.
func TestGrantWorkloadMarksAMissingValue(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	record := fix.named(t, project, held, secrets.GitHubToken, madeUpValue)
	key := domain.Key("d1", record.ID, 1)

	err := fix.values.Delete(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}

	_, err = fix.values.Put(t.Context(), key, []byte("not an object"))
	if err != nil {
		t.Fatal(err)
	}

	granted, err := fix.service.GrantWorkload(t.Context(), project, []string{held})
	if !errors.Is(err, secrets.ErrSecretNotFound) || granted != nil ||
		fix.database.records[record.ID].State != secrets.Missing {
		t.Errorf("%v, %v, record %+v", granted, err, fix.database.records[record.ID])
	}
}
