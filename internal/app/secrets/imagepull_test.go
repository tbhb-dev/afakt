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
	"testing/synctest"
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

// counted says whether a pull for p1 considers the record at now.
func counted(record secret.Secret, now time.Time) bool {
	expired := record.Expiry == secret.ExpiryExact && !now.Before(record.ExpiresAt)

	return record.ProjectID == "p1" && record.Type == secret.GitHubPackagesToken &&
		record.State != secret.Deleted && record.State != secret.Unchecked && !expired
}

// drawRecord draws a record relative to the bubble's clock.
func drawRecord(run *rapid.T, id string, now time.Time) secret.Secret {
	record := imageToken(id, rapid.Int64Range(1, 2).Draw(run, "created"))

	switch rapid.IntRange(0, 6).Draw(run, "difference") {
	case 0:
		record.ProjectID = "p2"
	case 1:
		record.Type = rapid.SampledFrom(secret.Types()).Draw(run, "type")
	case 2:
		record.State = rapid.SampledFrom([]secret.State{
			secret.Unchecked, secret.NeedsRotation, secret.Missing, secret.Deleted,
		}).Draw(run, "state")
	case 3, 4:
		record.Expiry = rapid.SampledFrom([]secret.Expiry{
			secret.ExpiryExact, secret.ExpiryEstimated, secret.ExpiryUnknown, secret.ExpiryNone,
		}).Draw(run, "expiry")
		record.ExpiresAt = now.Add(time.Duration(rapid.IntRange(-1, 1).Draw(run, "offset")) * time.Second)
		if rapid.Bool().Draw(run, "broken") {
			record.State = rapid.SampledFrom([]secret.State{secret.NeedsRotation, secret.Missing}).Draw(run, "badState")
		}
	}

	return record
}

// Whatever a project has, a pull ignores deleted, unchecked and exactly expired
// packages tokens, and decides by the newest of the rest. The audit entry comes first.
func TestGrantImagePull(t *testing.T) {
	t.Parallel()

	bubbleNow := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

	rapid.Check(t, func(run *rapid.T) {
		records := []secret.Secret{
			drawRecord(run, "a", bubbleNow),
			drawRecord(run, "b", bubbleNow),
			drawRecord(run, "c", bubbleNow),
		}

		var (
			fix    fixture
			values imageValues
			grant  secrets.Grant
			err    error
		)

		// rapid calls t.Deadline, so the bubble wraps only the service call.
		synctest.Test(t, func(t *testing.T) {
			if !time.Now().Equal(bubbleNow) {
				t.Fatalf("bubble clock %v != %v", time.Now(), bubbleNow)
			}

			fix, values = newImageFixture(records...)
			grant, err = fix.service.GrantImagePull(t.Context(), "p1")
		})

		var chosen secret.Secret

		found := false
		for _, record := range records {
			newer := record.CreatedAt.After(chosen.CreatedAt) ||
				record.CreatedAt.Equal(chosen.CreatedAt) && record.ID > chosen.ID
			if counted(record, bubbleNow) && (!found || newer) {
				chosen, found = record, true
			}
		}

		if found && chosen.State == secret.Ready {
			if err != nil || grant.SecretID != chosen.ID ||
				string(grant.Value()) != madeUpValue+chosen.ID {
				run.Fatalf("grant of %s: %v, want %s", grant.SecretID, err, chosen.ID)
			}

			checkPull(run, values, grant, chosen)
		} else if !errors.Is(err, secrets.ErrNoImageToken) || grant.ID != "" ||
			len(fix.database.entries)+len(values.reads) != 0 {
			run.Fatalf("chosen %+v: err %v, entries %v", chosen, err, fix.database.entries)
		}
	})
}

// checkPull expects a grant of got, with its audit entry before the read.
func checkPull(run *rapid.T, values imageValues, grant secrets.Grant, got secret.Secret) {
	var want secret.AuditEntry

	want.Event, want.SecretID, want.Version = secret.Granted, got.ID, got.Version
	want.GrantID, want.Part, want.Purpose = grant.ID, secret.ImageRegistry, secret.ImagePull

	entries := values.database.entries
	if !slices.Equal(entries, []secret.AuditEntry{want}) ||
		len(values.reads) != 1 || values.reads[keyOf(got)] != 1 {
		run.Fatalf("entries %+v, want %+v, reads %v", entries, want, values.reads)
	}
}

// TestGrantImagePullExpiry checks expiry and newer broken tokens on the virtual clock.
func TestGrantImagePullExpiry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		tok := func(id string, created int64, state secret.State, exp secret.Expiry, off time.Duration) secret.Secret {
			rec := imageToken(id, created)
			rec.State, rec.Expiry, rec.ExpiresAt = state, exp, now.Add(off)

			return rec
		}

		for name, test := range map[string]struct {
			records []secret.Secret
			wantID  string
			wantErr error
		}{
			"newest expired, older valid": {[]secret.Secret{
				tok("old", 1, secret.Ready, secret.ExpiryExact, time.Hour),
				tok("new", 2, secret.Ready, secret.ExpiryExact, -time.Second),
			}, "old", nil},
			"only expired": {[]secret.Secret{
				tok("old", 1, secret.Ready, secret.ExpiryExact, -time.Hour),
				tok("new", 2, secret.Ready, secret.ExpiryExact, -time.Second),
			}, "", secrets.ErrNoImageToken},
			"newest needs rotation, older ready": {[]secret.Secret{
				imageToken("old", 1),
				tok("new", 2, secret.NeedsRotation, secret.ExpiryExact, time.Hour),
			}, "", secrets.ErrNoImageToken},
			"newest missing, older ready": {[]secret.Secret{
				imageToken("old", 1),
				tok("new", 2, secret.Missing, secret.ExpiryUnknown, 0),
			}, "", secrets.ErrNoImageToken},
			"estimated expiry passed": {[]secret.Secret{
				tok("est", 1, secret.Ready, secret.ExpiryEstimated, -time.Hour),
			}, "est", nil},
			"exact expiry equals now": {[]secret.Secret{
				tok("old", 1, secret.Ready, secret.ExpiryExact, time.Hour),
				tok("eq", 2, secret.Ready, secret.ExpiryExact, 0),
			}, "old", nil},
			"only exact expiry equals now": {[]secret.Secret{
				tok("eq", 1, secret.Ready, secret.ExpiryExact, 0),
			}, "", secrets.ErrNoImageToken},
		} {
			fix, values := newImageFixture(test.records...)
			grant, err := fix.service.GrantImagePull(t.Context(), "p1")

			if !errors.Is(err, test.wantErr) || grant.SecretID != test.wantID ||
				(test.wantErr != nil && len(fix.database.entries)+len(values.reads) != 0) {
				t.Errorf("%s: (%q, %v) entries %+v reads %v",
					name, grant.SecretID, err, fix.database.entries, values.reads)
			}
		}
	})
}

type rawListStore struct{ *database }

func (s rawListStore) ListSecrets(context.Context) ([]secret.Secret, error) {
	return slices.Collect(maps.Values(s.records)), nil
}

// Even if a store returns deleted records, GrantImagePull ignores them.
func TestGrantImagePullIgnoresDeleted(t *testing.T) {
	t.Parallel()

	old, del := imageToken("old", 1), imageToken("del", 2)
	del.State = secret.Deleted

	fix, _ := newImageFixture(old, del)
	service := secrets.New(rawListStore{fix.database}, fix.values, fix.database, fix.lock,
		slog.New(slog.NewTextHandler(fix.output, nil)), "d1")

	if grant, err := service.GrantImagePull(t.Context(), "p1"); err != nil || grant.SecretID != "old" {
		t.Fatalf("got (%q, %v), want (\"old\", <nil>)", grant.SecretID, err)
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
