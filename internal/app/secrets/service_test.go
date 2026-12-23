// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const madeUpValue = "made-up-91c4"

var errDown = errors.New("database down")

// database is the records and the audit log in memory.
type database struct {
	port.SecretStore

	records           map[string]secret.Secret
	entries           []secret.AuditEntry
	insertErr, logErr error
	writes            bool // The insert happens even though it fails.
}

func (d *database) InsertSecret(_ context.Context, record secret.Secret) error {
	if d.insertErr == nil || d.writes {
		d.records[record.ID] = record
	}

	return d.insertErr
}

func (d *database) ReadSecret(_ context.Context, id string) (secret.Secret, error) {
	record, found := d.records[id]
	if !found {
		return record, secret.ErrNotFound
	}

	return record, nil
}

func (d *database) AppendSecretAudit(_ context.Context, entry secret.AuditEntry) error {
	if d.logErr == nil {
		d.entries = append(d.entries, entry)
	}

	return d.logErr
}

func (d *database) HasSecretCreation(_ context.Context, id string) (bool, error) {
	return slices.ContainsFunc(d.entries, func(e secret.AuditEntry) bool {
		return e.Event == secret.Created && e.SecretID == id
	}), d.logErr
}

// lock is the server's hold on the database.
type lock struct {
	err   error
	after int // Fail once Held has been called this many times (when > 0).
	calls int
}

func (l *lock) Held(context.Context) error {
	l.calls++
	if l.after > 0 && l.calls > l.after {
		return port.ErrServerLockLost
	}

	return l.err
}

func (*lock) Release() error { return nil }

type fixture struct {
	database *database
	values   *secretstoretest.Fake
	service  *secrets.Service
	output   *bytes.Buffer
	lock     *lock
}

func newFixture() fixture {
	var store database

	store.records = map[string]secret.Secret{}
	values, output := secretstoretest.NewFake(0), &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(output, nil))

	var held lock

	service := secrets.New(&store, values, &store, &held, log, "d1")

	return fixture{&store, values, service, output, &held}
}

func (fix fixture) add(t *testing.T, kind secret.Type) (secret.Secret, error) {
	t.Helper()

	var record secret.Secret

	record.Name, record.Type = "claude", kind

	//nolint:wrapcheck // The tests look at the service's own error.
	return fix.service.Create(t.Context(), "user", record, []byte(madeUpValue))
}

// check expects the number of items, and no value in anything but the store.
func (fix fixture) check(t *testing.T, items int, outputs ...any) {
	t.Helper()

	keys, err := fix.values.List(t.Context(), "")
	if err != nil || len(keys) != items {
		t.Errorf("items = %v, %v, want %d", keys, err, items)
	}

	db := fix.database
	all := fmt.Sprintf("%s %+v %+v %+v", fix.output, db.entries, db.records, outputs)

	if strings.Contains(all, madeUpValue) {
		t.Errorf("output holds the value: %s", all)
	}
}

func TestCreateAndGrant(t *testing.T) {
	t.Parallel()

	for _, kind := range secret.Types() {
		fix := newFixture()

		record, err := fix.add(t, kind)
		if err != nil {
			t.Fatal(err)
		}

		grant, err := fix.service.GrantModelRequests(t.Context(), record.ID, "launch")

		switch {
		case kind == secret.GitHubAppKey:
			if !errors.Is(err, secrets.ErrNotAllowed) || len(fix.database.entries) != 1 {
				t.Errorf("%s: %v", kind, err)
			}
		case err != nil || string(grant.Value()) != madeUpValue:
			t.Errorf("%s: %v", kind, err)
		case fix.database.entries[1].GrantID != grant.ID:
			t.Errorf("%s: entries %+v", kind, fix.database.entries)
		}

		fix.check(t, 1, grant, record, err)
	}
}

func TestFailures(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		breaks func(fixture)
		want   error
	}{
		"audit": {
			func(fix fixture) { fix.database.logErr = errDown }, secrets.ErrAuditUnavailable,
		},
		"store": {
			func(fix fixture) { fix.values.Fail(port.ErrSecretStoreLocked) },
			port.ErrSecretStoreLocked,
		},
		"record": {
			func(fix fixture) { fix.database.insertErr = secret.ErrNameTaken },
			secret.ErrNameTaken,
		},
	} {
		fix := newFixture()
		test.breaks(fix)

		_, err := fix.add(t, secret.ClaudeCodeOAuthToken)
		if !errors.Is(err, test.want) {
			t.Errorf("%s: %v", name, err)
		}

		fix.values.Fail(nil)
		fix.check(t, 0, err)
	}
}

func TestGrantNeedsAuditAndState(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	record, err := fix.add(t, secret.ClaudeCodeOAuthToken)
	if err != nil {
		t.Fatal(err)
	}

	fix.database.logErr = errDown
	// A locked store would answer differently if the service reached it.
	fix.values.Fail(port.ErrSecretStoreLocked)

	_, err = fix.service.GrantModelRequests(t.Context(), record.ID, "launch")
	if !errors.Is(err, secrets.ErrAuditUnavailable) || errors.Is(err, port.ErrSecretStoreLocked) {
		t.Errorf("without audit: %v", err)
	}

	for state, want := range map[secret.State]error{ //nolint:exhaustive // The refused states.
		secret.Deleted: secret.ErrNotFound, secret.NeedsRotation: secrets.ErrUnusable,
		secret.Missing: secrets.ErrUnusable,
	} {
		record.State = state
		fix.database.records[record.ID] = record

		_, err = fix.service.GrantModelRequests(t.Context(), record.ID, "launch")
		if !errors.Is(err, want) {
			t.Errorf("%s: %v", state, err)
		}
	}
}

func created(id string) secret.AuditEntry {
	var entry secret.AuditEntry

	entry.Event, entry.SecretID = secret.Created, id

	return entry
}

// A crash leaves what Create wrote before it: an entry, then also a value, then
// also a record.
func TestRecover(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	kept, err := fix.add(t, secret.ClaudeCodeOAuthToken)
	if err != nil {
		t.Fatal(err)
	}

	crashed, unexplained := secret.NewID(kept.CreatedAt), secret.NewID(kept.CreatedAt)
	fix.database.entries = append(fix.database.entries,
		created(crashed), created(secret.NewID(kept.CreatedAt)))

	for _, key := range []string{
		port.SecretKey("d1", crashed, 1), port.SecretKey("d1", unexplained, 1),
		port.SecretKey("other", crashed, 1),
	} {
		err = fix.values.Put(t.Context(), key, []byte(madeUpValue))
		if err != nil {
			t.Fatal(err)
		}
	}

	err = fix.service.Recover(t.Context())
	if err != nil || !strings.Contains(fix.output.String(), unexplained) {
		t.Errorf("Recover() = %v, log %s", err, fix.output)
	}

	fix.check(t, 3)
}

func TestLostLock(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	record, err := fix.add(t, secret.ClaudeCodeOAuthToken)
	if err != nil {
		t.Fatal(err)
	}

	crashed := secret.NewID(record.CreatedAt)
	fix.database.entries = append(fix.database.entries, created(crashed))

	err = fix.values.Put(t.Context(), port.SecretKey("d1", crashed, 1), []byte(madeUpValue))
	if err != nil {
		t.Fatal(err)
	}

	fix.lock.err = port.ErrServerLockLost

	grant, err := fix.service.GrantModelRequests(t.Context(), record.ID, "launch")
	if !errors.Is(err, port.ErrServerLockLost) || grant.ID != "" {
		t.Errorf("grant: %v", err)
	}

	_, createErr := fix.add(t, secret.ClaudeCodeOAuthToken)
	recoverErr := fix.service.Recover(t.Context())

	for _, err := range []error{createErr, recoverErr} {
		if !errors.Is(err, port.ErrServerLockLost) {
			t.Error(err)
		}
	}

	if len(fix.database.records) != 1 {
		t.Errorf("records = %v", fix.database.records)
	}

	fix.check(t, 2, createErr, recoverErr)
}

func TestCreateRefusesItsInput(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	var record secret.Secret

	record.Type = secret.ClaudeCodeOAuthToken

	_, emptyErr := fix.service.Create(t.Context(), "user", record, nil)
	_, typeErr := fix.add(t, "password")

	if !errors.Is(emptyErr, secrets.ErrEmptyValue) || !errors.Is(typeErr, secrets.ErrUnknownType) {
		t.Errorf("%v, %v", emptyErr, typeErr)
	}

	if len(fix.database.entries) != 0 {
		t.Errorf("entries = %v", fix.database.entries)
	}

	fix.check(t, 0)
}

func TestCreateRefusesTooLarge(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	fix.values = secretstoretest.NewFake(len(madeUpValue) - 1)
	fix.service = secrets.New(
		fix.database, fix.values, fix.database, fix.lock,
		slog.New(slog.NewTextHandler(fix.output, nil)), "d1",
	)

	_, err := fix.add(t, secret.ClaudeCodeOAuthToken)
	if !errors.Is(err, port.ErrSecretTooLarge) {
		t.Fatalf("Create() = %v, want ErrSecretTooLarge", err)
	}

	if len(fix.database.entries) != 0 {
		t.Errorf("entries = %v, want none", fix.database.entries)
	}

	fix.check(t, 0)
}

func TestRecoverRechecksLockBeforeDelete(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	var empty secret.Secret

	crashed := secret.NewID(empty.CreatedAt)
	fix.database.entries = append(fix.database.entries, created(crashed))

	key := port.SecretKey("d1", crashed, 1)

	err := fix.values.Put(t.Context(), key, []byte(madeUpValue))
	if err != nil {
		t.Fatal(err)
	}

	// First Held (after List) succeeds; second Held (before Delete) fails.
	fix.lock.after = 1

	err = fix.service.Recover(t.Context())
	if !errors.Is(err, port.ErrServerLockLost) {
		t.Fatalf("Recover() = %v, want ErrServerLockLost", err)
	}

	fix.check(t, 1)
}

// The record is there although its insert failed, so its value has to stay.
func TestInsertFailsAfterItWrote(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	fix.database.insertErr, fix.database.writes = errDown, true

	_, err := fix.add(t, secret.ClaudeCodeOAuthToken)
	if !errors.Is(err, errDown) || len(fix.database.records) != 1 {
		t.Errorf("Create() = %v, records %v", err, fix.database.records)
	}

	fix.check(t, 1, err)
}
