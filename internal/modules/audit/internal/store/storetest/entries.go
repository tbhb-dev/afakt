// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
)

const madeUp = "sk-made-up-value-7f3a9c51d2e84b60a1c5"

// maxActor is the length of the longest actor that the log takes.
const maxActor = 32

// No field takes a value of a secret, also behind a NUL, where SQLite stops counting.
func checkValues(t *testing.T, env world) {
	t.Helper()

	for name, field := range map[string]func(*audit.Record) *string{
		"action":  func(r *audit.Record) *string { return &r.Action.Name },
		"secret":  func(r *audit.Record) *string { return &r.SecretID },
		"actor":   func(r *audit.Record) *string { return &r.Actor },
		"grant":   func(r *audit.Record) *string { return &r.GrantID },
		"part":    func(r *audit.Record) *string { return &r.Part },
		"purpose": func(r *audit.Record) *string { return &r.Purpose },
		"launch":  func(r *audit.Record) *string { return &r.LaunchID },
	} {
		for _, value := range []string{madeUp, "a\x00" + madeUp} {
			record := granted()
			record.Actor = "operator"
			pointer := field(&record)
			*pointer = value

			if env.log.Write(t.Context(), record) == nil {
				t.Errorf("%s took %q", name, value)
			}
		}
	}

	record := created(madeUp)
	if env.log.Write(t.Context(), record) == nil {
		t.Error("the kind took a value")
	}

	// The database refuses it too.
	wantText(t, env.execute(t, `INSERT INTO audit_events (action, kind, secret_id, version)
		SELECT 'a', 'later', '`+env.key(t, "secret")+`', 1`), "audit_events_kind_check")
	env.left(t, 0)
}

// key is a new ID in the form that the database keeps.
func (w world) key(t *testing.T, prefix string) string {
	t.Helper()

	key, err := w.audit.ID(prefix, newID(prefix))
	must(t, err)

	return key
}

// A grant has its ID, its part, and its purpose, and only a grant has a launch. The
// words are the business of the module that logs.
func checkGrants(t *testing.T, env world) {
	t.Helper()

	for name, edit := range map[string]func(*audit.Record){
		"no grant ID":         func(r *audit.Record) { r.GrantID = "" },
		"no part":             func(r *audit.Record) { r.Part = "" },
		"no purpose":          func(r *audit.Record) { r.Purpose = "" },
		"a launch of nothing": func(r *audit.Record) { r.GrantID, r.Part, r.Purpose = "", "", "" },
	} {
		record := granted()
		edit(&record)

		err := env.log.Write(t.Context(), record)
		if err == nil || !strings.Contains(err.Error(), "audit_events_grant_check") {
			t.Errorf("%s: %v", name, err)
		}
	}

	loaded := granted()
	loaded.LaunchID, loaded.Part, loaded.Purpose = "", "another-part", "another-purpose"
	loaded.Actor = strings.Repeat("a", maxActor)
	must(t, env.log.Write(t.Context(), loaded))
	env.left(t, 0, loaded)

	long := granted()
	long.Actor = strings.Repeat("a", maxActor+1)
	wantText(t, env.log.Write(t.Context(), long), "audit_events_actor_check")
}

func checkAppendOnly(t *testing.T, env world) {
	t.Helper()

	kept := []audit.Record{created(audit.Act), granted()}
	for _, record := range kept {
		must(t, env.log.Write(t.Context(), record))
	}

	const columns = `INSERT INTO audit_events
		(sequence, action, kind, secret_id, version, actor) `

	const same = `SELECT sequence, action, kind, secret_id, version, 'other'
		FROM audit_events WHERE actor IS NOT NULL`

	attempts := []string{
		"UPDATE audit_events SET version=9", "DELETE FROM audit_events",
		"INSERT OR REPLACE INTO audit_events" + strings.TrimPrefix(columns,
			"INSERT INTO audit_events") + same,
	}

	if env.postgres {
		attempts = []string{
			"UPDATE audit_events SET version=9", "DELETE FROM audit_events",
			"TRUNCATE audit_events",
			`INSERT INTO audit_events (id, action, kind, secret_id, version)
				SELECT id, action, kind, secret_id, version FROM audit_events
				ON CONFLICT (id) DO UPDATE SET version=9`,
		}
	}

	for _, attempt := range attempts {
		wantText(t, env.execute(t, attempt), "audit_events is append-only")
	}

	env.left(t, 0, kept...)
}

// The entries come back in the order of writing, also two of one time.
func checkRead(t *testing.T, env world) {
	t.Helper()

	first, other := created(audit.Act), created(audit.Act)
	second := granted()
	second.SecretID = first.SecretID

	for _, record := range []audit.Record{first, other, second} {
		must(t, env.log.Write(t.Context(), record))
	}

	must(t, env.execute(t, `INSERT INTO audit_events
		(created_at, action, kind, secret_id, version, actor)
		SELECT created_at, action, kind, secret_id, version, 'last' FROM audit_events
		WHERE actor='operator' ORDER BY sequence LIMIT 1`))

	last := first
	last.Actor = "last"

	var query audit.Query

	entries := env.read(t, query, first, other, second, last)
	if len(entries) == 0 || !entries[0].At.Equal(entries[len(entries)-1].At) {
		t.Fatalf("the copy has another time: %+v", entries)

		return // For the nil analyzer.
	}

	start := entries[0].At
	query.SecretID = first.SecretID
	env.read(t, query, first, second, last)

	query.From, query.Until = start, start.Add(time.Minute)
	env.read(t, query, first, second, last)

	query.From, query.Until = start.Add(time.Minute), time.Time{}
	env.read(t, query)

	query.SecretID, query.From, query.Until = "", time.Time{}, start
	env.read(t, query)

	query.SecretID = "secret_mistaken"
	_, err := env.log.Read(t.Context(), query)
	wantText(t, err, "invalid resource ID")

	// Another module's transaction can't read, as with any store.
	err = inTx(t, env.caller, func(ctx context.Context) error {
		var everything audit.Query

		_, err := env.log.Read(ctx, everything)

		return err
	})
	wantText(t, err, "another module has a transaction open")
}

func (w world) read(t *testing.T, query audit.Query, want ...audit.Record) []audit.Entry {
	t.Helper()

	entries, err := w.log.Read(t.Context(), query)
	must(t, err)

	got := make([]audit.Record, 0, len(entries))
	for _, entry := range entries {
		got = append(got, entry.Record)
	}

	if !slices.Equal(got, want) {
		t.Errorf("%+v: got %+v, want %+v", query, got, want)
	}

	return entries
}

func checkHas(t *testing.T, env world) {
	t.Helper()

	record := created(audit.Act)
	has := func(name, secretID string, want bool) {
		t.Helper()

		got, err := env.log.Has(t.Context(), audit.Action{Name: name, Kind: audit.Act}, secretID)
		must(t, err)

		if got != want {
			t.Errorf("Has(%s, %s) = %t", name, secretID, got)
		}
	}

	has(creation, record.SecretID, false)
	must(t, env.log.Write(t.Context(), record))
	has(creation, record.SecretID, true)
	has(grant, record.SecretID, false)
	has(creation, newID("secret"), false)

	_, err := env.log.Has(t.Context(), record.Action, "secret_mistaken")
	wantText(t, err, "invalid resource ID")

	err = inTx(t, env.caller, func(ctx context.Context) error {
		_, err := env.log.Has(ctx, record.Action, record.SecretID)

		return err
	})
	wantText(t, err, "another module has a transaction open")
}

// The record of a new secret is in the log before the module's transaction, which then
// has its own change.
func checkRegistry(t *testing.T, env world) {
	t.Helper()

	record := created(audit.Act)

	logger, err := audit.NewRegistry(env.log).Logger(record.Action)
	if err != nil || logger == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	must(t, logger.Log(t.Context(), record))
	must(t, inTx(t, env.caller, func(ctx context.Context) error {
		env.change(ctx, t)

		return nil
	}))
	env.left(t, 1, record)
}
