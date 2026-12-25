// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// imageValues notes each read of a value, with the number of audit entries by then.
type imageValues struct {
	*secretstoretest.Fake

	database *database
	reads    map[string]int
}

func (v imageValues) Get(ctx context.Context, key string) ([]byte, error) {
	v.reads[key] = len(v.database.entries)

	return v.Fake.Get(ctx, key) //nolint:wrapcheck // The service gets the fake's own error.
}

// newImageFixture stores these records, each with a value that ends with its ID.
func newImageFixture(records ...secret.Secret) (fixture, imageValues) {
	fix := newFixture()
	values := imageValues{fix.values, fix.database, map[string]int{}}
	fix.service = secrets.New(fix.database, values, fix.database, fix.lock,
		slog.New(slog.NewTextHandler(fix.output, nil)), "d1")

	for _, record := range records {
		fix.database.records[record.ID] = record
		_ = fix.values.Put(context.Background(), keyOf(record), []byte(madeUpValue+record.ID))
	}

	return fix, values
}

func keyOf(record secret.Secret) string { return port.SecretKey("d1", record.ID, record.Version) }

func imageToken(id string, created int64) secret.Secret {
	var record secret.Secret

	record.ID, record.ProjectID, record.Version = id, "p1", 1
	record.Type, record.State = secret.GitHubPackagesToken, secret.Ready
	record.CreatedAt = time.Unix(created, 0)

	return record
}

// usable says whether a pull for p1 may use the record.
func usable(record secret.Secret) bool {
	return record.ProjectID == "p1" && record.Type == secret.GitHubPackagesToken &&
		record.State == secret.Ready
}

// drawRecord draws a record that differs from a usable one in one way at most.
func drawRecord(run *rapid.T, id string) secret.Secret {
	record := imageToken(id, rapid.Int64Range(1, 2).Draw(run, "created"))

	switch rapid.IntRange(0, 5).Draw(run, "difference") {
	case 0:
		record.ProjectID = "p2"
	case 1:
		record.Type = rapid.SampledFrom(secret.Types()).Draw(run, "type")
	case 2:
		record.State = rapid.SampledFrom([]secret.State{
			secret.Unchecked, secret.NeedsRotation, secret.Missing, secret.Deleted,
		}).Draw(run, "state")
	}

	return record
}

// Whatever a project has, a pull gets only its newest checked packages token, and
// between equal times the one with the greatest ID. The audit entry comes first.
func TestGrantImagePull(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		fix, values := newImageFixture(
			drawRecord(run, "a"), drawRecord(run, "b"), drawRecord(run, "c"),
		)
		records := slices.Collect(maps.Values(fix.database.records))
		grant, err := fix.service.GrantImagePull(run.Context(), "p1")

		if slices.ContainsFunc(records, usable) {
			if err != nil || string(grant.Value()) != madeUpValue+grant.SecretID {
				run.Fatalf("grant of %s: %v", grant.SecretID, err)
			}

			checkPull(run, values, grant)
		} else if !errors.Is(err, secrets.ErrNoImageToken) || grant.ID != "" ||
			len(fix.database.entries)+len(values.reads) != 0 {
			run.Fatalf("no usable token: %v, entries %v", err, fix.database.entries)
		}
	})
}

// checkPull expects a grant of the right record, with its audit entry before the read.
func checkPull(run *rapid.T, values imageValues, grant secrets.Grant) {
	got := values.database.records[grant.SecretID]

	for _, other := range values.database.records {
		newer := other.CreatedAt.After(got.CreatedAt) ||
			other.CreatedAt.Equal(got.CreatedAt) && other.ID > got.ID
		if !usable(got) || usable(other) && newer {
			run.Fatalf("got %+v although there is %+v", got, other)
		}
	}

	var want secret.AuditEntry

	want.Event, want.SecretID, want.Version = secret.Granted, got.ID, got.Version
	want.GrantID, want.Part, want.Purpose = grant.ID, secret.ImageRegistry, secret.ImagePull

	entries := values.database.entries
	if !slices.Equal(entries, []secret.AuditEntry{want}) ||
		len(values.reads) != 1 || values.reads[keyOf(got)] != 1 {
		run.Fatalf("entries %+v, want %+v, reads %v", entries, want, values.reads)
	}
}

// A failure gives no value, and never the older token.
func TestGrantImagePullFails(t *testing.T) {
	t.Parallel()

	older, newer := imageToken("b", 1), imageToken("a", 2)
	store := func(err error) func(fixture) { return func(fix fixture) { fix.values.Fail(err) } }

	for name, test := range map[string]struct {
		breaks         func(fixture)
		want           error
		entries, reads int
	}{
		"nothing": {func(fixture) {}, nil, 1, 1},
		"no item": {
			func(fix fixture) { _ = fix.values.Delete(context.Background(), keyOf(newer)) },
			secrets.ErrNoImageToken, 1, 1,
		},
		"locked": {store(port.ErrSecretStoreLocked), port.ErrSecretStoreLocked, 1, 1},
		"denied": {store(port.ErrSecretStoreDenied), port.ErrSecretStoreDenied, 1, 1},
		"unavailable": {
			store(port.ErrSecretStoreUnavailable), port.ErrSecretStoreUnavailable, 1, 1,
		},
		"unanswered": {
			store(port.ErrSecretStoreUnanswered), port.ErrSecretStoreUnanswered, 1, 1,
		},
		"no audit log": {
			func(fix fixture) { fix.database.logErr = errDown },
			secrets.ErrAuditUnavailable, 0, 0,
		},
		"no records": {func(fix fixture) { fix.database.listErr = errDown }, errDown, 0, 0},
		"no lock": {
			func(fix fixture) { fix.lock.err = port.ErrServerLockLost },
			port.ErrServerLockLost, 0, 0,
		},
		"late lock": { // The lock goes while a person answers the prompt.
			func(fix fixture) { fix.lock.after = 1 }, port.ErrServerLockLost, 1, 1,
		},
	} {
		fix, values := newImageFixture(older, newer)
		test.breaks(fix)

		grant, err := fix.service.GrantImagePull(t.Context(), "p1")
		if !errors.Is(err, test.want) || (grant.ID == "") != (test.want != nil) ||
			errors.Is(err, secrets.ErrNoImageToken) != (name == "no item") {
			t.Errorf("%s: grant %v, %v, want %v", name, grant, err, test.want)
		}

		_, fellBack := values.reads[keyOf(older)]
		if fellBack || len(values.reads) != test.reads ||
			len(fix.database.entries) != test.entries {
			t.Errorf("%s: reads %v, entries %+v", name, values.reads, fix.database.entries)
		}

		if strings.Contains(fmt.Sprint(fix.output, grant, err), madeUpValue) {
			t.Errorf("%s: the log, the grant or the error shows the value", name)
		}
	}
}
