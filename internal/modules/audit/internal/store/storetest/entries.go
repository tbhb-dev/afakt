// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"crypto/sha256"
	"errors"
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

	if !sameRecords(got, want) {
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

// joined is the record of a worker's join, with all that one has.
func joined() audit.Record {
	var record audit.Record

	record.Action = audit.Action{Name: "workers.join", Kind: audit.Change}
	record.WorkerID, record.WorkerTokenID = newID("worker"), newID("worker_token")
	record.Name, record.Address = "studio-2", "2001:db8::1"
	record.KeySHA256 = strings.Repeat("0a", sha256.Size)

	return record
}

// longestSerial is the longest serial number of a certificate, of 20 bytes.
const longestSerial = "ffffffffffffffffffffffffffffffffffffffff"

// The record of an identity has no secret, and a refusal is written on its own, also
// of an action whose record needs a transaction.
func checkIdentities(t *testing.T, env world) {
	t.Helper()

	join := joined()

	must(t, inTx(t, env.caller, func(ctx context.Context) error {
		return env.log.Write(ctx, join)
	}))

	var issued, refused, reissued audit.Record

	reissued.Action = audit.Action{Name: "workload-tokens.reissue", Kind: audit.HandOver}
	reissued.WorkerID, reissued.Address = join.WorkerID, "2001:db8::2"
	reissued.WorkloadInstanceID = newID("workload_instance")
	reissued.TokenJTI = strings.TrimPrefix(newID("worker"), "worker_")

	issued.Action = audit.Action{Name: "certificates.issue", Kind: audit.HandOver}
	issued.WorkerID, issued.Serial, issued.Address = join.WorkerID, longestSerial, "127.0.0.1"

	refused.Action, refused.Address = join.Action, "192.0.2.7"
	refused.Rule, refused.Count = "certificate-request-hash", 3

	must(t, env.log.Write(t.Context(), issued))
	must(t, env.log.Write(t.Context(), refused))
	must(t, env.log.Write(t.Context(), reissued))
	env.left(t, 0, join, issued, refused, reissued)

	var created, ended audit.Record

	created.Action = audit.Action{Name: "auth-tokens.create", Kind: audit.Change}
	created.AFTokenID, created.Actor = newID("af_token"), "uid:501"
	created.ExpiresAt = time.Date(2027, 1, 2, 12, 5, 0, 0, time.UTC)
	created.Claims = clientClaims()
	ended.Action = audit.Action{Name: "auth.delete", Kind: audit.After}
	ended.AFID, ended.Computer = "0b6f0a57-6a2d-5c4e-9d3b-1f2a3c4d5e6a", "2-studio.local"
	ended.AFKind, ended.Proof, ended.Route = "superuser", "certificate", "DELETE /v1/auth/session"

	must(t, inTx(t, env.caller, func(ctx context.Context) error {
		return errors.Join(env.log.Write(ctx, created), env.log.Write(ctx, ended))
	}))
	env.left(t, 0, join, issued, refused, reissued, created, ended)

	// The record of a change itself still needs its transaction.
	if env.log.Write(t.Context(), joined()) == nil {
		t.Error("a change without a transaction has a record")
	}
}

func checkIdentityValues(t *testing.T, env world) {
	t.Helper()

	for name, field := range map[string]func(*audit.Record) *string{
		"worker":  func(r *audit.Record) *string { return &r.WorkerID },
		"token":   func(r *audit.Record) *string { return &r.WorkerTokenID },
		"name":    func(r *audit.Record) *string { return &r.Name },
		"address": func(r *audit.Record) *string { return &r.Address },
		"key":     func(r *audit.Record) *string { return &r.KeySHA256 },
		"serial":  func(r *audit.Record) *string { return &r.Serial },
		"instance": func(r *audit.Record) *string {
			return &r.WorkloadInstanceID
		},
		"jti":        func(r *audit.Record) *string { return &r.TokenJTI },
		"af token":   func(r *audit.Record) *string { return &r.AFTokenID },
		"af sign-in": func(r *audit.Record) *string { return &r.AFID },
		"computer":   func(r *audit.Record) *string { return &r.Computer },
		"rule":       func(r *audit.Record) *string { return &r.Rule },
	} {
		// A name can't hold anything with an uppercase letter, a dot, or an underscore,
		// as a token, a key, a pasted string and a certificate request have.
		for _, value := range []string{"eyJh.eyJz.c2ln", "afakt_wt_eyJh", "a\x00eyJh.eyJz"} {
			record := joined()
			record.Rule = "form"
			pointer := field(&record)
			*pointer = value

			if env.log.Write(t.Context(), record) == nil {
				t.Errorf("%s took %q", name, value)
			}
		}
	}

	nameless := created(audit.Act)
	nameless.SecretID, nameless.Version = "", 0
	wantText(t, env.log.Write(t.Context(), nameless), "audit_events_secret_check")

	counted := joined()
	counted.Count = 2

	wantText(t, inTx(t, env.caller, func(ctx context.Context) error {
		return env.log.Write(ctx, counted)
	}), "audit_events_refusal_check")
	env.left(t, 0)
}
