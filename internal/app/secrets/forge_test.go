// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	appIDField = "appID"
	// madeUpAppID is long, so that nothing else prints its digits.
	madeUpAppID = 7340981265
)

// newAppFixture stores these records, each with the data of an App whose key ends with its ID.
func newAppFixture(records ...secret.Secret) (fixture, imageValues) {
	fix, values := newImageFixture()

	for _, record := range records {
		fix.database.records[record.ID] = record
		data := secret.NewData(map[string]any{
			appIDField: float64(madeUpAppID), "privateKey": madeUpValue + record.ID,
		})
		encoded, _ := data.Encode()
		_, _ = fix.values.Put(context.Background(), keyOf(record), encoded)
	}

	return fix, values
}

func appRecord(id, project, name string) secret.Secret {
	var record secret.Secret

	record.ID, record.ProjectID, record.Name, record.Version = id, project, name, 3
	record.Type, record.State = secret.GitHubApp, secret.Unchecked

	return record
}

// leaks says whether any of these prints the key or the App's ID.
func leaks(fix fixture, outputs ...any) bool {
	all := fmt.Sprintf("%s %+v %+v", fix.output, fix.database.entries, outputs)
	all += fmt.Sprintf(" %v %s %#v", outputs, outputs, outputs)

	return strings.Contains(all, madeUpValue) ||
		strings.Contains(all, strconv.Itoa(madeUpAppID))
}

// Whatever the projects have, only the github-app with the name in the project gets out,
// and only while it's ready or unchecked. The audit entry comes before the read, and the
// record stays as it is.
func TestGrantPullRequests(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		// Two secrets of a project that aren't deleted never share a name.
		var records []secret.Secret

		for _, place := range [][2]string{{"p1", "forge"}, {"p1", "spare"}, {"p2", "forge"}} {
			if !rapid.Bool().Draw(run, "exists") {
				continue
			}

			record := appRecord(place[0]+place[1], place[0], place[1])
			record.Type = rapid.OneOf(
				rapid.Just(secret.GitHubApp), rapid.SampledFrom(secret.Types()),
			).Draw(run, "type")
			record.State = rapid.SampledFrom([]secret.State{
				secret.Ready, secret.Unchecked, secret.NeedsRotation, secret.Missing,
				secret.Deleted,
			}).Draw(run, "state")
			records = append(records, record)
		}

		fix, values := newAppFixture(records...)
		grant, err := fix.service.GrantPullRequests(context.Background(), "p1", "forge")

		chosen := fix.database.records["p1forge"]
		want := appRefusal(chosen)

		if leaks(fix, grant, err) {
			run.Fatalf("the output shows the App: %v, %v", grant, err)
		}

		if want != nil {
			if !errors.Is(err, want) || grant.ID != "" ||
				len(fix.database.entries)+len(values.reads) != 0 {
				run.Fatalf("%+v: %v, entries %v", chosen, err, fix.database.entries)
			}

			return
		}

		checkAppGrant(run, fix, values, grant, err, chosen)
	})
}

// appRefusal is why the record with the name in the project gives nothing, or nil.
func appRefusal(record secret.Secret) error {
	switch {
	case record.ID == "" || record.State == secret.Deleted:
		return secret.ErrNotFound
	case record.Type != secret.GitHubApp:
		return secrets.ErrNotAllowed
	case record.State != secret.Ready && record.State != secret.Unchecked:
		return secrets.ErrUnusable
	}

	return nil
}

func checkAppGrant(
	run *rapid.T, fix fixture, values imageValues, grant secrets.Grant, err error,
	chosen secret.Secret,
) {
	run.Helper()

	if err != nil || grant.SecretID != chosen.ID || grant.Version != chosen.Version ||
		grant.AppID() != madeUpAppID || string(grant.Value()) != madeUpValue+chosen.ID {
		run.Fatalf("grant %v, %v of %+v", grant, err, chosen)
	}

	var want secret.AuditEntry

	want.Event, want.SecretID, want.Version = secret.Granted, chosen.ID, chosen.Version
	want.GrantID, want.Part, want.Purpose = grant.ID, secret.ForgePort, secret.PullRequests

	if !slices.Equal(fix.database.entries, []secret.AuditEntry{want}) ||
		values.reads[keyOf(chosen)] != 1 || len(values.reads) != 1 {
		run.Fatalf("entries %+v, reads %v", fix.database.entries, values.reads)
	}

	if fix.database.records[chosen.ID] != chosen {
		run.Fatalf("the record changed: %+v", fix.database.records[chosen.ID])
	}
}

// A failure gives nothing, and a value that's gone marks the secret as missing.
func TestGrantPullRequestsFails(t *testing.T) {
	t.Parallel()

	record := appRecord("a", "p1", "forge")

	for name, test := range map[string]struct {
		breaks         func(fixture)
		want           error
		entries, reads int
		state          secret.State
	}{
		"item gone": {
			func(fix fixture) { _ = fix.values.Delete(context.Background(), keyOf(record)) },
			secret.ErrSecretNotFound, 1, 1, secret.Missing,
		},
		"unfit item": {
			func(fix fixture) {
				_ = fix.values.Delete(context.Background(), keyOf(record))
				_, _ = fix.values.Put(context.Background(), keyOf(record), []byte("{}"))
			},
			secret.ErrSecretNotFound, 1, 1, secret.Missing,
		},
		"locked": {
			func(fix fixture) { fix.values.Fail(secret.ErrSecretStoreLocked) },
			secret.ErrSecretStoreLocked, 1, 1, secret.Unchecked,
		},
		"audit down": {
			func(fix fixture) { fix.database.logErr = errDown },
			secrets.ErrAuditUnavailable, 0, 0, secret.Unchecked,
		},
		"no records": {
			func(fix fixture) { fix.database.listErr = errDown },
			errDown, 0, 0, secret.Unchecked,
		},
		"lock lost": {
			func(fix fixture) { fix.lock.err = ownership.ErrServerLockLost },
			ownership.ErrServerLockLost, 0, 0, secret.Unchecked,
		},
		"lock lost late": { // The lock goes while a person answers the prompt.
			func(fix fixture) { fix.lock.after = 1 },
			ownership.ErrServerLockLost, 1, 1, secret.Unchecked,
		},
	} {
		fix, values := newAppFixture(record)
		test.breaks(fix)

		grant, err := fix.service.GrantPullRequests(t.Context(), "p1", "forge")
		if !errors.Is(err, test.want) || grant.ID != "" || grant.SecretID != "" {
			t.Errorf("%s: grant %v, %v, want %v", name, grant, err, test.want)
		}

		state := fix.database.records[record.ID].State
		if len(fix.database.entries) != test.entries || len(values.reads) != test.reads ||
			state != test.state || leaks(fix, grant, err) {
			t.Errorf("%s: entries %+v, reads %v, state %s",
				name, fix.database.entries, values.reads, state)
		}
	}
}

// A caller that has left gets nothing.
func TestGrantPullRequestsCancelled(t *testing.T) {
	t.Parallel()

	fix, values := newAppFixture(appRecord("a", "p1", "forge"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	grant, err := fix.service.GrantPullRequests(ctx, "p1", "forge")
	if !errors.Is(err, context.Canceled) || grant.ID != "" ||
		len(fix.database.entries)+len(values.reads) != 0 {
		t.Errorf("grant %v, %v, entries %+v", grant, err, fix.database.entries)
	}
}

// No other grant gives out the App.
func TestOtherGrantsRefuseApp(t *testing.T) {
	t.Parallel()

	record := appRecord("a", "p1", "forge")
	fix, values := newAppFixture(record)

	_, profile := fix.service.GrantForProfile(t.Context(), record.ID)
	_, model := fix.service.GrantModelRequests(t.Context(), record.ID, "launch")
	_, image := fix.service.GrantImagePull(t.Context(), "p1")

	if !errors.Is(profile, secrets.ErrNotAllowed) || !errors.Is(model, secrets.ErrNotAllowed) ||
		image == nil || len(fix.database.entries)+len(values.reads) != 0 {
		t.Errorf("errors %v, %v, %v, entries %+v", profile, model, image, fix.database.entries)
	}
}
