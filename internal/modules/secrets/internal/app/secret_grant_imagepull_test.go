// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/actions"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

// imageValues notes each read of a value, with the number of audit entries by then.
type imageValues struct {
	*secretstest.Fake

	database *database
	reads    map[string]int
}

func (v imageValues) Get(ctx context.Context, key string) ([]byte, error) {
	v.reads[key] = len(v.database.entries)

	return v.Fake.Get(ctx, key)
}

// newImageFixture stores these records, each with a value that ends with its ID.
func newImageFixture(records ...secrets.Secret) (fixture, imageValues) {
	fix := newFixture()
	values := imageValues{fix.values, fix.database, map[string]int{}}
	fix.service = app.New(fix.database, values, fix.database, fix.lock,
		slog.New(slog.NewTextHandler(fix.output, nil)), "d1")

	for _, record := range records {
		fix.database.records[record.ID] = record
		_, _ = fix.values.Put(
			context.Background(),
			keyOf(record),
			item(record.Type, madeUpValue+record.ID),
		)
	}

	return fix, values
}

func keyOf(record secrets.Secret) string { return domain.Key("d1", record.ID, record.Version) }

func imageToken(id string, created int64) secrets.Secret {
	var record secrets.Secret

	record.ID, record.ProjectID, record.Version = id, "p1", 1
	record.Type, record.State = secrets.GitHubPackagesToken, secrets.Ready
	record.CreatedAt = time.Unix(created, 0)

	return record
}

// counted says whether a pull for p1 considers the record at now.
func counted(record secrets.Secret, now time.Time) bool {
	expired := record.Expiry == secrets.ExpiryExact && !now.Before(record.ExpiresAt)

	return record.ProjectID == "p1" && record.Type == secrets.GitHubPackagesToken &&
		record.State != secrets.Deleted && record.State != secrets.Unchecked && !expired
}

// drawRecord draws a record relative to the bubble's clock.
func drawRecord(run *rapid.T, id string, now time.Time) secrets.Secret {
	record := imageToken(id, rapid.Int64Range(1, 2).Draw(run, "created"))

	switch rapid.IntRange(0, 6).Draw(run, "difference") {
	case 0:
		record.ProjectID = "p2"
	case 1:
		record.Type = rapid.SampledFrom(secrets.Types()).Draw(run, "type")
	case 2:
		record.State = rapid.SampledFrom([]secrets.State{
			secrets.Unchecked, secrets.NeedsRotation, secrets.Missing, secrets.Deleted,
		}).Draw(run, "state")
	case 3, 4:
		record.Expiry = rapid.SampledFrom([]secrets.Expiry{
			secrets.ExpiryExact, secrets.ExpiryEstimated, secrets.ExpiryUnknown, secrets.ExpiryNone,
		}).Draw(run, "expiry")
		off := time.Duration(rapid.IntRange(-1, 1).Draw(run, "off")) * time.Second
		record.ExpiresAt = now.Add(off)

		if rapid.Bool().Draw(run, "broken") {
			bad := []secrets.State{secrets.NeedsRotation, secrets.Missing}
			record.State = rapid.SampledFrom(bad).Draw(run, "bad")
		}
	}

	return record
}

func newestCounted(records []secrets.Secret, now time.Time) (secrets.Secret, bool) {
	var chosen secrets.Secret

	found := false

	for _, rec := range records {
		newer := rec.CreatedAt.After(chosen.CreatedAt) ||
			rec.CreatedAt.Equal(chosen.CreatedAt) && rec.ID > chosen.ID
		if counted(rec, now) && (!found || newer) {
			chosen, found = rec, true
		}
	}

	return chosen, found
}

// Whatever a project has, a pull ignores deleted, unchecked and exactly expired
// packages tokens, and decides by the newest of the rest. The audit entry comes first.
func TestGrantImagePull(t *testing.T) {
	t.Parallel()

	now := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

	rapid.Check(t, func(run *rapid.T) {
		records := []secrets.Secret{
			drawRecord(run, "a", now), drawRecord(run, "b", now), drawRecord(run, "c", now),
		}

		var (
			fix    fixture
			values imageValues
			grant  secrets.Grant
			err    error
		)

		// rapid calls t.Deadline, so the bubble wraps only the service call.
		synctest.Test(t, func(t *testing.T) {
			fix, values = newImageFixture(records...)
			grant, err = fix.service.GrantImagePull(t.Context(), "p1")
		})

		chosen, found := newestCounted(records, now)

		if found && chosen.State == secrets.Ready {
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
func checkPull(run *rapid.T, values imageValues, grant secrets.Grant, got secrets.Secret) {
	var want audit.Entry

	want.Action, want.SecretID, want.Version = actions.Granted(), got.ID, got.Version
	want.GrantID, want.Part, want.Purpose = grant.ID, secrets.ImageRegistry, secrets.ImagePull

	if !reflect.DeepEqual(values.database.entries, []audit.Entry{want}) ||
		len(values.reads) != 1 || values.reads[keyOf(got)] != 1 {
		run.Fatalf("entries %+v, want %+v, reads %v", values.database.entries, want, values.reads)
	}
}

type rawListStore struct{ *database }

func (s rawListStore) ListSecrets(context.Context) ([]secrets.Secret, error) {
	return slices.Collect(maps.Values(s.records)), nil
}

// TestGrantImagePullExpiry checks expiry and newer broken tokens on the virtual clock.
func TestGrantImagePullExpiry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		now, ready, exact := time.Now(), secrets.Ready, secrets.ExpiryExact
		est, unk := secrets.ExpiryEstimated, secrets.ExpiryUnknown
		tok := func(
			id string, at int64, st secrets.State, ex secrets.Expiry, d time.Duration,
		) secrets.Secret {
			rec := imageToken(id, at)
			rec.State, rec.Expiry, rec.ExpiresAt = st, ex, now.Add(d)

			return rec
		}

		const priorID = "prior"

		prior := imageToken(priorID, 1)
		valid := tok(priorID, 1, ready, exact, time.Hour)
		check := func(name, want string, recs ...secrets.Secret) {
			fix, values := newImageFixture(recs...)
			log := slog.New(slog.NewTextHandler(fix.output, nil))
			svc := app.New(
				rawListStore{fix.database}, values, fix.database, fix.lock, log, "d1",
			)
			grant, err := svc.GrantImagePull(t.Context(), "p1")

			if want == "" && (!errors.Is(err, secrets.ErrNoImageToken) ||
				len(fix.database.entries)+len(values.reads) != 0) {
				t.Errorf("%s: (%q, %v) entries %+v reads %v",
					name, grant.SecretID, err, fix.database.entries, values.reads)
			} else if want != "" && (err != nil || grant.SecretID != want) {
				t.Errorf("%s: got (%q, %v), want %q", name, grant.SecretID, err, want)
			}
		}

		check("newest expired", priorID, valid, tok("new", 2, ready, exact, -time.Second))
		check("only expired", "",
			tok(priorID, 1, ready, exact, -time.Hour), tok("new", 2, ready, exact, -time.Second))
		check("needs rotation", "", prior, tok("new", 2, secrets.NeedsRotation, exact, time.Hour))
		check("newest missing", "", prior, tok("new", 2, secrets.Missing, unk, 0))
		check("estimated past", "est", tok("est", 1, ready, est, -time.Hour))
		check("exact at now", priorID, valid, tok("eq", 2, ready, exact, 0))
		check("only exact now", "", tok("eq", 1, ready, exact, 0))
		check("deleted in list", priorID, prior, tok("del", 2, secrets.Deleted, unk, 0))
	})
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
		"locked": {store(secrets.ErrSecretStoreLocked), secrets.ErrSecretStoreLocked, 1, 1},
		"denied": {store(secrets.ErrSecretStoreDenied), secrets.ErrSecretStoreDenied, 1, 1},
		"unavailable": {
			store(secrets.ErrSecretStoreUnavailable), secrets.ErrSecretStoreUnavailable, 1, 1,
		},
		"unanswered": {
			store(secrets.ErrSecretStoreUnanswered), secrets.ErrSecretStoreUnanswered, 1, 1,
		},
		"no audit log": {
			func(fix fixture) { fix.database.logErr = errDown },
			secrets.ErrAuditUnavailable, 0, 0,
		},
		"no records": {func(fix fixture) { fix.database.listErr = errDown }, errDown, 0, 0},
		"no lock": {
			func(fix fixture) { fix.lock.err = ownership.ErrServerLockLost },
			ownership.ErrServerLockLost, 0, 0,
		},
		"late lock": { // The lock goes while a person answers the prompt.
			func(fix fixture) { fix.lock.after = 1 }, ownership.ErrServerLockLost, 1, 1,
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
