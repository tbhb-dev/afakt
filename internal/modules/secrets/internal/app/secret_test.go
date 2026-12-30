// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/actions"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

const (
	madeUpValue = "made-up-91c4"
	secretName  = "claude"
)

var errDown = errors.New("database down")

// database is the records and the audit log in memory.
type database struct {
	app.Records

	records           map[string]secrets.Secret
	entries           []audit.Entry
	insertErr, logErr error
	readErr, listErr  error
	moveErr           error
	afterMove         error
	writes            bool // The insert happens even though it fails.
	working           int  // How many more calls work before the errors count.
}

func (d *database) InsertSecret(_ context.Context, record secrets.Secret) error {
	err := d.fail(d.insertErr)
	if err == nil || d.writes {
		record.CreatedAt = time.Unix(1, 0).UTC()
		d.records[record.ID] = record
	}

	return err
}

func (d *database) MoveSecretVersion(
	_ context.Context,
	secretID string,
	_ uint64,
	v secrets.Value,
) error {
	record := d.records[secretID]
	record.Version = v.Version
	d.records[secretID], d.readErr = record, d.afterMove

	return d.moveErr
}

func (d *database) SetSecretState(
	_ context.Context, read secrets.Secret, next secrets.State, reason string,
) error {
	record := d.records[read.ID]
	record.State, record.StateReason = next, reason
	d.records[read.ID] = record

	return nil
}

func (d *database) ReadSecret(_ context.Context, secretID string) (secrets.Secret, error) {
	err := d.fail(d.readErr)
	if err != nil {
		return secrets.Secret{}, err
	}

	record, found := d.records[secretID]
	if !found {
		return record, secrets.ErrNotFound
	}

	return record, nil
}

func (d *database) ListSecrets(context.Context) ([]secrets.Secret, error) {
	var records []secrets.Secret

	for _, record := range d.records {
		if record.State != secrets.Deleted {
			records = append(records, record)
		}
	}

	return records, d.fail(d.listErr)
}

func (d *database) AppendSecretAudit(_ context.Context, entry audit.Entry) error {
	err := d.fail(d.logErr)
	if err == nil {
		d.entries = append(d.entries, entry)
	}

	return err
}

func (d *database) HasSecretCreation(_ context.Context, id string) (bool, error) {
	return slices.ContainsFunc(d.entries, func(e audit.Entry) bool {
		return e.Event == actions.Created && e.SecretID == id
	}), d.fail(d.logErr)
}

// fail counts one call, and returns err unless the call still works.
func (d *database) fail(err error) error {
	if d.working > 0 {
		d.working--

		return nil
	}

	return err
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
		return ownership.ErrServerLockLost
	}

	return l.err
}

type fixture struct {
	database *database
	values   *secretstest.Fake
	service  *app.Service
	output   *bytes.Buffer
	lock     *lock
}

func newFixture() fixture {
	var store database

	store.records = map[string]secrets.Secret{}
	values, output := secretstest.NewFake(0), &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(output, nil))

	var held lock

	service := app.New(&store, values, &store, &held, log, "d1")

	return fixture{&store, values, service, output, &held}
}

// item is what the store keeps for dataOf.
func item(kind secrets.Type, value string) []byte {
	encoded, _ := dataOf(kind, value).Encode()

	return encoded
}

func (fix fixture) add(t *testing.T, kind secrets.Type) (secrets.Secret, error) {
	t.Helper()

	var record secrets.Secret

	record.Name, record.Type = secretName, kind

	return fix.service.Create(t.Context(), "user", record, dataOf(kind, madeUpValue))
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

func TestCheckNew(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // Each case sets the fields it needs.
	for _, test := range []struct {
		label             string
		name, project     string
		kind              secrets.Type
		state             secrets.State
		lock, store, list error
		want              error
	}{
		{label: "taken", name: secretName, project: "p1", want: secrets.ErrNameTaken},
		{label: "different name", name: "other", project: "p1"},
		{label: "different project", name: secretName, project: "p2"},
		{label: "freed by deletion", name: secretName, project: "p1", state: secrets.Deleted},
		{label: "unknown type", kind: "password", want: secrets.ErrUnknownType},
		{label: "invalid name", name: madeUpValue + "?", want: secrets.ErrInvalidName},
		{label: "lost lock", name: secretName, lock: ownership.ErrServerLockLost, want: ownership.ErrServerLockLost},
		{label: "locked store", name: secretName, store: secrets.ErrSecretStoreLocked, want: secrets.ErrSecretStoreLocked},
		{label: "list failure", name: secretName, list: errDown, want: errDown},
	} {
		fix := newFixture()
		fix.lock.err, fix.database.listErr = test.lock, test.list
		fix.values.Fail(test.store)

		var existing, record secrets.Secret

		existing.ID, existing.Name, existing.ProjectID, existing.Type = "old", secretName, "p1", secrets.GitHubPackagesToken
		existing.State = test.state
		fix.database.records[existing.ID] = existing

		record.Name, record.ProjectID, record.Type = test.name, test.project, test.kind
		if record.Type == "" {
			record.Type = secrets.ClaudeCodeOAuthToken
		}

		err := fix.service.CheckNew(t.Context(), record)
		if !errors.Is(err, test.want) {
			t.Errorf("%s: CheckNew() = %v, want %v", test.label, err, test.want)
		}

		if len(fix.database.entries) != 0 || len(fix.database.records) != 1 ||
			fix.database.records[existing.ID] != existing {
			t.Errorf("%s: CheckNew changed the database", test.label)
		}

		fix.values.Fail(nil)
		fix.check(t, 0, err)
	}
}

func ExampleService_CheckNew() {
	ctx := context.Background()
	fix := newFixture()

	var record secrets.Secret

	record.ProjectID, record.Type, record.Name = "p1", secrets.ClaudeCodeOAuthToken, "primary"
	record.State = secrets.Ready

	fmt.Println("Name check:", fix.service.CheckNew(ctx, record))

	stored, err := fix.service.Create(ctx, "user", record, dataOf(record.Type, madeUpValue))
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Printf("Saved: %s (%s), timestamp present: %t\n",
		stored.Name, stored.State, !stored.CreatedAt.IsZero())
	fmt.Println("Repeat name check:", fix.service.CheckNew(ctx, record))

	// Output:
	// Name check: <nil>
	// Saved: primary (ready), timestamp present: true
	// Repeat name check: secret name already exists in the project
}

func TestCreateReturnsStoredRecord(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		input, want secrets.State
		readErr     error
	}{
		{secrets.Ready, secrets.Ready, nil},
		{"", secrets.Unchecked, nil},
		{secrets.Missing, secrets.Unchecked, nil},
		{secrets.Ready, secrets.Ready, errDown},
	} {
		fix := newFixture()
		fix.database.readErr = test.readErr

		var record secrets.Secret

		record.Name, record.Type, record.State = secretName, secrets.ClaudeCodeOAuthToken, test.input
		before := time.Now()

		got, err := fix.service.Create(
			t.Context(),
			"user",
			record,
			dataOf(record.Type, madeUpValue),
		)
		if err != nil || got.State != test.want || got.CreatedAt.IsZero() {
			t.Fatalf("Create(%q) = %+v, %v", test.input, got, err)
		}

		if test.readErr != nil &&
			(got.CreatedAt.Before(before) || got.CreatedAt.After(time.Now())) {
			t.Errorf("fallback CreatedAt = %v, want current time", got.CreatedAt)
		}

		stored := fix.database.records[got.ID]
		if test.readErr != nil {
			stored.CreatedAt = got.CreatedAt
		}

		if got != stored {
			t.Errorf("Create(%q) = %+v, want %+v", test.input, got, stored)
		}

		fix.check(t, 1, got, err)
	}
}

// notForModels are the types that no grant of the LLM gateway hands out.
func notForModels() []secrets.Type {
	return []secrets.Type{
		secrets.GitHubApp, secrets.GitHubPackagesToken, secrets.GitHubToken, secrets.SSHKey,
	}
}

func TestCreateAndGrant(t *testing.T) {
	t.Parallel()

	for _, kind := range secrets.Types() {
		fix := newFixture()

		record, err := fix.add(t, kind)
		if err != nil {
			t.Fatal(err)
		}

		grant, err := fix.service.GrantModelRequests(t.Context(), record.ID, "launch")

		switch {
		case slices.Contains(notForModels(), kind):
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
			func(fix fixture) { fix.values.Fail(secrets.ErrSecretStoreLocked) },
			secrets.ErrSecretStoreLocked,
		},
		"value": { // The store's status is fine, and then it refuses the value.
			func(fix fixture) { fix.values.FailAfter(1, secrets.ErrSecretStoreLocked) },
			secrets.ErrSecretStoreLocked,
		},
		"late lock": { // The lock goes while the value is written.
			func(fix fixture) { fix.lock.after = 1 }, ownership.ErrServerLockLost,
		},
		"record": {
			func(fix fixture) { fix.database.insertErr = secrets.ErrNameTaken },
			secrets.ErrNameTaken,
		},
	} {
		fix := newFixture()
		test.breaks(fix)

		_, err := fix.add(t, secrets.ClaudeCodeOAuthToken)
		if !errors.Is(err, test.want) || len(fix.database.records) != 0 {
			t.Errorf("%s: %v, records %v", name, err, fix.database.records)
		}

		fix.values.Fail(nil)
		fix.check(t, 0, err)
	}
}

// People see a secret in every state but deleted.
func TestView(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	stored, err := fix.add(t, secrets.ClaudeCodeOAuthToken)
	if err != nil {
		t.Fatal(err)
	}

	got, err := fix.service.View(t.Context(), stored.ID)
	if err != nil || got != stored {
		t.Errorf("got %+v, %v, want %+v", got, err, stored)
	}

	stored.State = secrets.Deleted
	fix.database.records[stored.ID] = stored

	_, err = fix.service.View(t.Context(), stored.ID)
	if !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("a deleted secret: %v", err)
	}

	_, err = fix.service.View(t.Context(), "gone")
	if !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("a secret that nobody created: %v", err)
	}
}

func TestGrantNeedsAuditAndState(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	record, err := fix.add(t, secrets.ClaudeCodeOAuthToken)
	if err != nil {
		t.Fatal(err)
	}

	fix.database.logErr = errDown
	// A locked store would answer differently if the service reached it.
	fix.values.Fail(secrets.ErrSecretStoreLocked)

	_, err = fix.service.GrantModelRequests(t.Context(), record.ID, "launch")
	if !errors.Is(err, secrets.ErrAuditUnavailable) ||
		errors.Is(err, secrets.ErrSecretStoreLocked) {
		t.Errorf("without audit: %v", err)
	}

	for state, want := range map[secrets.State]error{ //nolint:exhaustive // The refused states.
		secrets.Deleted: secrets.ErrNotFound, secrets.NeedsRotation: secrets.ErrUnusable,
		secrets.Missing: secrets.ErrUnusable,
	} {
		record.State = state
		fix.database.records[record.ID] = record

		_, err = fix.service.GrantModelRequests(t.Context(), record.ID, "launch")
		if !errors.Is(err, want) {
			t.Errorf("%s: %v", state, err)
		}
	}
}

func TestGrantForProfile(t *testing.T) {
	t.Parallel()

	for _, kind := range secrets.Types() {
		fix := newFixture()

		record, err := fix.add(t, kind)
		if err != nil {
			t.Fatal(err)
		}

		grant, err := fix.service.GrantForProfile(t.Context(), record.ID)

		var want audit.Entry

		want.Event, want.SecretID, want.Version = actions.Granted, record.ID, record.Version
		want.GrantID, want.Part, want.Purpose = grant.ID, secrets.LLMGateway, secrets.ProfileLoad

		switch {
		case slices.Contains(notForModels(), kind):
			if !errors.Is(err, secrets.ErrNotAllowed) || len(fix.database.entries) != 1 {
				t.Errorf("%s: %v", kind, err)
			}
		case err != nil || string(grant.Value()) != madeUpValue:
			t.Errorf("%s: %v", kind, err)
		case fix.database.entries[1] != want:
			t.Errorf("%s: entries %+v, want %+v", kind, fix.database.entries, want)
		}

		fix.check(t, 1, grant, record, err)
	}
}

func TestGrantForProfileRefuses(t *testing.T) {
	t.Parallel()

	state := func(state secrets.State) func(fixture, secrets.Secret) {
		return func(fix fixture, record secrets.Secret) {
			record.State = state
			fix.database.records[record.ID] = record
		}
	}

	for name, test := range map[string]struct {
		breaks func(fixture, secrets.Secret)
		want   error
	}{
		"deleted":        {state(secrets.Deleted), secrets.ErrNotFound},
		"needs rotation": {state(secrets.NeedsRotation), secrets.ErrUnusable},
		"missing":        {state(secrets.Missing), secrets.ErrUnusable},
		"no audit log": {
			func(fix fixture, _ secrets.Secret) { fix.database.logErr = errDown },
			secrets.ErrAuditUnavailable,
		},
		"no lock": {
			func(fix fixture, _ secrets.Secret) { fix.lock.err = ownership.ErrServerLockLost },
			ownership.ErrServerLockLost,
		},
	} {
		fix := newFixture()

		record, err := fix.add(t, secrets.ClaudeCodeOAuthToken)
		if err != nil {
			t.Fatal(err)
		}

		test.breaks(fix, record)
		// A read of the locked store would answer differently.
		fix.values.Fail(secrets.ErrSecretStoreLocked)

		grant, err := fix.service.GrantForProfile(t.Context(), record.ID)
		if !errors.Is(err, test.want) || errors.Is(err, secrets.ErrSecretStoreLocked) ||
			grant.ID != "" || len(fix.database.entries) != 1 {
			t.Errorf("%s: %v, entries %+v", name, err, fix.database.entries)
		}

		fix.values.Fail(nil)
		fix.check(t, 1, grant, err)
	}
}

func created(id string) audit.Entry {
	var entry audit.Entry

	entry.Event, entry.SecretID = actions.Created, id

	return entry
}

// A crash leaves what Create wrote before it: an entry, then also a value, then
// also a record.
func TestRecover(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	kept, err := fix.add(t, secrets.ClaudeCodeOAuthToken)
	if err != nil {
		t.Fatal(err)
	}

	crashed, unexplained := secrets.NewID(
		kept.CreatedAt,
		idbytes.New(),
	), secrets.NewID(
		kept.CreatedAt,
		idbytes.New(),
	)
	fix.database.entries = append(fix.database.entries,
		created(crashed), created(secrets.NewID(kept.CreatedAt, idbytes.New())))

	for _, key := range []string{
		domain.Key("d1", crashed, 1), domain.Key("d1", unexplained, 1),
		domain.Key("other", crashed, 1),
	} {
		_, err = fix.values.Put(t.Context(), key, []byte(madeUpValue))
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

	record, err := fix.add(t, secrets.ClaudeCodeOAuthToken)
	if err != nil {
		t.Fatal(err)
	}

	crashed := secrets.NewID(record.CreatedAt, idbytes.New())
	fix.database.entries = append(fix.database.entries, created(crashed))

	_, err = fix.values.Put(t.Context(), domain.Key("d1", crashed, 1), []byte(madeUpValue))
	if err != nil {
		t.Fatal(err)
	}

	// The lock can go between Recover's list and its delete.
	fix.lock.after = fix.lock.calls + 1
	lateErr := fix.service.Recover(t.Context())
	// Or while a person answers the prompt for a value.
	fix.lock.after = fix.lock.calls + 1
	late, lateGrantErr := fix.service.GrantModelRequests(t.Context(), record.ID, "launch")
	fix.lock.err = ownership.ErrServerLockLost

	grant, err := fix.service.GrantModelRequests(t.Context(), record.ID, "launch")
	if !errors.Is(err, ownership.ErrServerLockLost) || grant.ID != "" {
		t.Errorf("grant: %v", err)
	}

	_, createErr := fix.add(t, secrets.ClaudeCodeOAuthToken)
	recoverErr := fix.service.Recover(t.Context())

	for _, err := range []error{lateErr, lateGrantErr, createErr, recoverErr} {
		if !errors.Is(err, ownership.ErrServerLockLost) {
			t.Error(err)
		}
	}

	if len(fix.database.records) != 1 || late.ID != "" {
		t.Errorf("records = %v, late grant %v", fix.database.records, late)
	}

	fix.check(t, 2, createErr, recoverErr)
}

// A read that fails says nothing about the record, so the value has to stay.
func TestRecoverFailsHalfway(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	for range 2 {
		_, err := fix.add(t, secrets.ClaudeCodeOAuthToken)
		if err != nil {
			t.Fatal(err)
		}
	}

	fix.database.working, fix.database.readErr = 1, errDown

	err := fix.service.Recover(t.Context())
	if !errors.Is(err, errDown) {
		t.Errorf("Recover() = %v", err)
	}

	fix.check(t, 2, err)
}

// Calls that wait while another one is at the keychain's prompt end at once when
// their callers give up, and do nothing. The other one goes on.
func TestCancelWhileWaiting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fix := newFixture()

		record, err := fix.add(t, secrets.ClaudeCodeOAuthToken)
		if err != nil {
			t.Fatal(err)
		}

		prompt := &blockingValues{fix.values, make(chan struct{}), make(chan struct{})}
		service := app.New(
			fix.database, prompt, fix.database, fix.lock, slog.New(slog.DiscardHandler), "d1",
		)
		fix.service = service
		first, ended := make(chan error, 1), make(chan error, 5)

		go func() { _, err := fix.add(t, secrets.ClaudeCodeOAuthToken); first <- err }()

		<-prompt.started

		ctx, cancel := context.WithCancel(t.Context())
		end := func(call string, err error) { ended <- fmt.Errorf("%s: %w", call, err) }

		go func() { end("check", service.CheckNew(ctx, record)) }()
		go func() { _, err := service.Create(ctx, "", record, dataOf(record.Type, "a")); end("create", err) }()
		go func() { _, err := service.GrantForProfile(ctx, record.ID); end("grant", err) }()
		go func() { _, err := service.GrantImagePull(ctx, "p1"); end("image grant", err) }()
		go func() { end("recover", service.Recover(ctx)) }()

		synctest.Wait()

		early := len(ended)

		cancel()
		synctest.Wait()

		if early != 0 || len(ended) != cap(ended) {
			t.Fatalf("%d calls ended before the cancellation, %d in all", early, len(ended))
		}

		for range cap(ended) {
			err := <-ended
			if !errors.Is(err, secrets.ErrSecretStoreUnavailable) ||
				!errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		}

		close(prompt.release)

		_, next := service.GrantForProfile(t.Context(), record.ID)

		err = errors.Join(<-first, next)
		if err != nil || len(fix.database.records) != 2 {
			t.Errorf("after the prompt: %v, records %v", err, fix.database.records)
		}

		fix.check(t, 2, err)
	})
}

func TestCreateRefusesItsInput(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	var record secrets.Secret

	record.Type = secrets.ClaudeCodeOAuthToken

	_, emptyErr := fix.service.Create(t.Context(), "user", record, secrets.NewData(nil))
	_, typeErr := fix.add(t, "password")

	small := secretstest.NewFake(len(madeUpValue) - 1)
	fix.service = app.New(fix.database, small, fix.database, fix.lock, slog.Default(), "d1")
	_, sizeErr := fix.add(t, secrets.ClaudeCodeOAuthToken)

	if !hasCode(emptyErr, secrets.ValueInvalid) || !errors.Is(typeErr, secrets.ErrUnknownType) ||
		!errors.Is(sizeErr, secrets.ErrSecretTooLarge) {
		t.Errorf("%v, %v, %v", emptyErr, typeErr, sizeErr)
	}

	if len(fix.database.entries) != 0 {
		t.Errorf("entries = %v", fix.database.entries)
	}

	fix.check(t, 0)
}

// The record is there although its insert failed, so its value has to stay.
func TestInsertFailsAfterItWrote(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	fix.database.insertErr, fix.database.writes = errDown, true

	_, err := fix.add(t, secrets.ClaudeCodeOAuthToken)
	if !errors.Is(err, errDown) || len(fix.database.records) != 1 {
		t.Errorf("Create() = %v, records %v", err, fix.database.records)
	}

	fix.check(t, 1, err)
}

const oldSignIn = `{"token":{"access_token":"old-a","refresh_token":"old-r",` +
	`"expiry":"2000-01-01T00:00:00Z"},"unified":true}`

type renewalCase struct {
	state                      secrets.State
	before, after, lockAt      int
	atStop, version            uint64
	move, read, refresh, again error
}

func TestRenewalRecovery(t *testing.T) {
	t.Parallel()

	for _, test := range map[string]renewalCase{
		"lost reply":    {secrets.Ready, 1, 1, 0, 2, 2, errDown, nil, nil, nil},
		"unreadable":    {secrets.Ready, 1, 1, 0, 2, 2, errDown, errDown, errDown, nil},
		"already saved": {secrets.Ready, 2, 1, 0, 2, 2, nil, nil, nil, nil},
		"tombstone":     {secrets.Deleted, 2, 2, 0, 1, 1, nil, nil, secrets.ErrNotFound, secrets.ErrNotFound},
		"lost lock":     {secrets.Ready, 1, 1, 4, 1, 2, nil, nil, ownership.ErrServerLockLost, nil},
	} {
		synctest.Test(t, test.check)
	}
}

func (test renewalCase) check(t *testing.T) {
	t.Helper()

	ctx, fix, homes := t.Context(), newFixture(), new(fakeHomes)
	fix.database.moveErr, fix.database.afterMove, fix.lock.after = test.move, test.read, test.lockAt

	var record secrets.Secret

	record.ID, record.Type, record.State, record.Version = "agy", secrets.AgyLogin, test.state, 1
	fix.database.records[record.ID] = record

	for i, value := range [][]byte{item(secrets.AgyLogin, oldSignIn), item(secrets.AgyLogin, madeUp)}[:test.before] {
		_, _ = fix.values.Put(ctx, domain.Key("d1", record.ID, uint64(i+1)), value)
	}

	var calls int

	vendor := provider(func(context.Context) error {
		calls++

		// The replacement arrives after the provider's 45 seconds.
		time.Sleep(time.Minute)

		return nil
	})
	providers := oneProv(vendor)
	providers[secrets.AgyLogin] = vendor
	creator := app.NewCreator(fix.service, providers, homes, nil)

	leaving, cancel := context.WithTimeout(ctx, time.Nanosecond)
	defer cancel()

	_ = creator.Refresh(leaving, record.ID, 1)

	err := creator.Refresh(ctx, record.ID, 1)
	if !errors.Is(err, test.refresh) || (homes.active.Load() != 0) != (test.read != nil) {
		t.Fatalf("renewal error=%v, homes=%d", err, homes.active.Load())
	}

	stopping, stop := context.WithTimeout(ctx, time.Second)
	defer stop()

	stopErr := creator.Shutdown(stopping)
	if stopErr != nil || fix.database.records[record.ID].Version != test.atStop {
		t.Fatalf("shutdown=%v, version=%d", stopErr, fix.database.records[record.ID].Version)
	}

	fix.database.readErr, fix.lock.after = nil, 0
	err = app.NewCreator(fix.service, providers, homes, nil).Refresh(ctx, record.ID, 1)
	record.Version = test.version

	if got := fix.database.records[record.ID]; got != record ||
		!errors.Is(err, test.again) || calls != 2-test.before || homes.active.Load() != 0 {
		t.Fatalf("version=%d, state=%s, renewals=%d, homes=%d, error=%v",
			got.Version, got.State, calls, homes.active.Load(), err)
	}

	fix.check(t, test.after)
}

// lateValues writes the second version of the agy sign-in 36 hours after its Put has failed.
type lateValues struct {
	app.ValueStore

	writes int
}

func (v *lateValues) Put(ctx context.Context, key string, value []byte) (<-chan struct{}, error) {
	if key != domain.Key("d1", "agy", 2) {
		done, err := v.ValueStore.Put(ctx, key, value)

		return done, errors.Join(err)
	}

	v.writes++

	settled, item := make(chan struct{}), bytes.Clone(value)

	go func() {
		defer close(settled)

		time.Sleep(36 * time.Hour)

		_, _ = v.ValueStore.Put(context.WithoutCancel(ctx), key, item)
	}()

	return settled, &secrets.PutPendingError{Err: errDown}
}

// addSignIn adds an agy sign-in that has expired.
func (fix fixture) addSignIn(t *testing.T) secrets.Secret {
	t.Helper()

	var record secrets.Secret

	record.ID, record.Type, record.State, record.Version = "agy", secrets.AgyLogin, secrets.Ready, 1
	fix.database.records[record.ID] = record

	_, err := fix.values.Put(
		t.Context(),
		domain.Key("d1", record.ID, 1),
		item(record.Type, oldSignIn),
	)
	if err != nil {
		t.Fatal(err)
	}

	return record
}

// A server that creates no secrets, and has working folders for vendors' tools, renews no
// sign-in: it makes no home and starts no tool.
func TestRenewalRefused(t *testing.T) {
	t.Parallel()

	fix, homes, calls := newFixture(), new(fakeHomes), 0
	record := fix.addSignIn(t)
	vendor := provider(func(context.Context) error {
		calls++

		return nil
	})
	providers := oneProv(vendor)
	providers[secrets.AgyLogin] = vendor
	creator := app.NewCreator(fix.service, providers, homes, app.ErrPostgres)

	err := creator.Refresh(t.Context(), record.ID, 1)
	if !errors.Is(err, app.ErrPostgres) || homes.made.Load() != 0 || calls != 0 {
		t.Errorf("renewal = %v, %d homes made, %d tool calls", err, homes.made.Load(), calls)
	}
}

// brokenValues fails its second List, which is the first one of a save.
type brokenValues struct {
	app.ValueStore

	lists int
}

func (v *brokenValues) List(ctx context.Context, prefix string) ([]string, error) {
	v.lists++
	if v.lists == 2 {
		return nil, errDown
	}

	keys, err := v.ValueStore.List(ctx, prefix)

	return keys, errors.Join(err)
}

// renewing has the fixture's parts, but these values and this vendor of sign-ins.
func (fix fixture) renewing(
	values app.ValueStore, homes *fakeHomes, vendor provider,
) (*app.Service, *app.Creator) {
	log := slog.New(slog.NewTextHandler(fix.output, nil))
	service := app.New(fix.database, values, fix.database, fix.lock, log, "d1")
	providers := oneProv(vendor)
	providers[secrets.AgyLogin] = vendor

	return service, app.NewCreator(service, providers, homes, nil)
}

// A save that fails is tried again after a minute, and not before. Without the lock, or
// after a cancel, nothing writes anymore.
func TestFailedSave(t *testing.T) {
	t.Parallel()

	for label, test := range map[string]struct {
		breaks func(fixture, *app.Creator) // Right before the save.
		want   error
		later  uint64 // The version after a minute.
	}{
		"the store fails": {func(fixture, *app.Creator) {}, errDown, 2},
		"the lock is lost": {
			func(fix fixture, _ *app.Creator) { fix.lock.err = ownership.ErrServerLockLost },
			ownership.ErrServerLockLost, 1,
		},
		"the renewal is cancelled": {
			func(_ fixture, creator *app.Creator) { creator.CancelRenewals() },
			context.Canceled, 1,
		},
	} {
		synctest.Test(t, func(t *testing.T) {
			fix, homes := newFixture(), new(fakeHomes)
			record := fix.addSignIn(t)

			var creator *app.Creator

			_, creator = fix.renewing(
				&brokenValues{fix.values, 0},
				homes,
				func(context.Context) error {
					test.breaks(fix, creator)

					return nil
				},
			)
			err := creator.Refresh(t.Context(), record.ID, 1)

			time.Sleep(59 * time.Second)
			synctest.Wait()

			waits := homes.active.Load() == 1 // Its home stays for as long as the renewal runs.

			time.Sleep(2 * time.Second)
			synctest.Wait()

			got := fix.database.records[record.ID].Version
			if !errors.Is(err, test.want) || got != test.later || waits != (got == 2) ||
				homes.active.Load() != 0 {
				t.Errorf("%s: %v, version %d, waited: %t, homes %d",
					label, err, got, waits, homes.active.Load())
			}

			fix.check(t, 1)
		})
	}
}

// While the write of a renewed sign-in hangs, the other secrets still work, the log says
// so, and nothing writes over the only replacement. Once the write has ended, the
// replacement is current, unless the renewal ended first.
func TestPendingRenewal(t *testing.T) {
	t.Parallel()

	for label, test := range map[string]struct {
		cancel  time.Duration
		version uint64
		items   int
	}{
		"the write ends first":   {48 * time.Hour, 2, 4},
		"the renewal ends first": {13 * time.Hour, 1, 5},
	} {
		synctest.Test(t, func(t *testing.T) {
			fix, homes := newFixture(), new(fakeHomes)
			other, addErr := fix.add(t, secrets.ClaudeCodeOAuthToken)

			record, late := fix.addSignIn(t), &lateValues{fix.values, 0}
			service, creator := fix.renewing(
				late,
				homes,
				func(context.Context) error { return nil },
			)

			defer time.AfterFunc(test.cancel, creator.CancelRenewals).Stop()

			for _, name := range []string{"at-once", "half-a-day-later"} {
				request := newReq([]byte(madeUpValue), true)
				request.Record.Name = name

				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				renewErr := creator.Refresh(ctx, record.ID, 1)
				_, grantErr := service.GrantForProfile(ctx, other.ID)
				_, createErr := creator.Create(ctx, request)

				cancel()

				err := errors.Join(addErr, grantErr, createErr)
				if err != nil || !errors.Is(renewErr, errDown) {
					t.Errorf("%s, %s: other secrets: %v, renewal: %v", label, name, err, renewErr)
				}

				time.Sleep(12 * time.Hour)
			}

			// The replacement's temporary home stays for as long as the renewal runs.
			runs := homes.active.Load() != 0

			time.Sleep(12 * time.Hour)
			synctest.Wait()

			got := fix.database.records[record.ID].Version
			if got != test.version || late.writes != 1 || runs != (got == 2) ||
				!strings.Contains(fix.output.String(), "sign-in-not-renewed") {
				t.Errorf("%s: version %d, %d writes, a day later the renewal runs: %t, log %q",
					label, got, late.writes, runs, fix.output)
			}

			fix.check(t, test.items)
		})
	}
}
