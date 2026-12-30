// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package events_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	projectID = "project_01kc000000e008000000000001"
	agentID   = "agent_01kc000000e008000000000001"
)

// module stands for a module with a table of records.
type module struct {
	handle   *database.Handle
	postgres bool
	// other is the handle of another module of the same database.
	other *database.Handle
}

// onBoth runs a check on a database of each kind. The helpers that open them add
// the migrations of the outbox and the history.
func onBoth(t *testing.T, check func(*testing.T, module)) {
	t.Helper()

	const table = "CREATE TABLE records (id TEXT NOT NULL);"

	records := databasetest.Set(20990101000001, "create_records", table, table)

	for name, open := range map[string]func(testing.TB, ...fs.FS) *database.DB{
		"sqlite": sqlitetest.Open, "postgresql": pgtest.Open,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			db := open(t, records)
			check(t, module{db.For("mine"), name == "postgresql", db.For("other")})
		})
	}
}

// create writes a record and then hands its change over, as a module's store does.
func (m module) create(ctx context.Context, change history.Change) error {
	transaction, err := m.handle.Tx(ctx)
	if err != nil {
		return err
	}

	_, err = transaction.ExecContext(ctx, "INSERT INTO records (id) VALUES ($1)", change.RecordID)
	if err != nil {
		return err
	}

	return events.RecordChange(ctx, m.handle, change)
}

// pool runs work with the pool, outside any transaction.
func (m module) pool(t *testing.T, work func(database.Querier) error) error {
	t.Helper()

	pool, err := m.handle.Querier(t.Context())
	if err != nil {
		t.Fatal(err)

		return nil // For the nil analyzer.
	}

	return work(pool)
}

func (m module) execute(t *testing.T, statement string) error {
	t.Helper()

	return m.pool(t, func(pool database.Querier) error {
		_, err := pool.ExecContext(t.Context(), statement)

		return err
	})
}

// scan reads the one row of a query.
func (m module) scan(t *testing.T, query string, args []any, into ...any) {
	t.Helper()

	must(t, m.pool(t, func(pool database.Querier) error {
		return pool.QueryRowContext(t.Context(), query, args...).Scan(into...)
	}))
}

func (m module) text(t *testing.T, query string, args ...any) string {
	t.Helper()

	var found string

	m.scan(t, query, args, &found)

	return found
}

// wantRows checks the rows of the records, the history, and the outbox.
func (m module) wantRows(t *testing.T, want string) {
	t.Helper()

	got := m.text(t, `SELECT (SELECT count(*) FROM records) || ' ' ||
		(SELECT count(*) FROM record_revisions) || ' ' || (SELECT count(*) FROM outbox_messages)`)
	if got != want {
		t.Fatalf("records, revisions, and events: %s, want %s", got, want)
	}
}

func (m module) key(t *testing.T, prefix, identifier string) string {
	t.Helper()

	key, err := m.handle.ID(prefix, identifier)
	must(t, err)

	return key
}

func projectChange() history.Change {
	var change history.Change

	// The databases keep microseconds, and the event has the time in UTC.
	zone := time.FixedZone("east", 3600)
	change.HappenedAt = time.Date(2026, 1, 2, 4, 4, 5, 123456789, zone)
	change.Kind, change.RecordID, change.ProjectID = history.Project, projectID, projectID
	change.Revision, change.Actor = 1, history.Actor{Kind: history.Agent, ID: agentID}
	change.Reason, change.SourceURL = "imported", "https://example.com/1"
	change.Fields = []history.Field{{Name: "slug", Value: ""}, {Name: "name", Value: "afakt"}}

	return change
}

const happened = "2026-01-02T03:04:05.123456Z"

// event is the one event of a record, and its subject. It checks the ID's form.
func (m module) event(t *testing.T) (string, string) {
	t.Helper()

	var key, subject string

	const query = "SELECT id, subject FROM outbox_messages WHERE published_at IS NULL"

	m.scan(t, query, nil, &key, &subject)

	_, err := typeid.FromUUID("message", key)
	must(t, err)

	return key, subject
}

// wantDocument compares the event's document, byte for byte on SQLite. PostgreSQL
// keeps the value and not the bytes.
func (m module) wantDocument(t *testing.T, identifier, want string) {
	t.Helper()

	const query = "SELECT count(*) FROM outbox_messages WHERE id=$1 AND event_document=$2"

	if got := m.text(t, query, identifier, want); got != "1" {
		t.Errorf("event %s, want %s",
			m.text(t, "SELECT event_document FROM outbox_messages"), want)
	}
}

func TestRecordChange(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		must(t, env.handle.InTx(t.Context(), func(ctx context.Context) error {
			return env.create(ctx, projectChange())
		}))
		env.wantRows(t, "1 1 1")

		const columns = `SELECT id FROM record_revisions WHERE project_id=$1 AND record_kind='project'
			AND record_id=$1 AND revision=1 AND actor_kind='agent' AND actor_id=$2 AND happened_at=$3
			AND reason='imported' AND changed_fields=$4 AND source_url='https://example.com/1'`

		instant, err := time.Parse(time.RFC3339Nano, happened)
		must(t, err)

		key := env.text(t, columns, env.key(t, "project", projectID), env.key(t, "agent", agentID),
			env.handle.TimeValue(instant), `{"name":"afakt","slug":""}`)
		_, err = env.handle.PublicID("record_revision", key)
		must(t, err)

		identifier, subject := env.event(t)
		if want := "afakt.events." + projectID + ".project." + projectID; subject != want {
			t.Errorf("subject %s, want %s", subject, want)
		}

		env.wantDocument(t, identifier, `{"specversion":"1.0","id":"`+identifier+
			`","source":"urn:afakt:server","type":"dev.afakt.project.changed","time":"`+happened+
			`","afaktproject":"`+projectID+`","data":{"kind":"project","id":"`+projectID+
			`","revision":1}}`)
	})
}

// A record of the server has no project, and the operator has no ID.
func TestRecordChangeOfTheServer(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		change := projectChange()
		change.ProjectID, change.Reason, change.SourceURL = "", "", ""
		change.Actor = history.Actor{Kind: history.Operator, ID: ""}

		must(t, env.handle.InTx(t.Context(), func(ctx context.Context) error {
			return env.create(ctx, change)
		}))

		const empty = `SELECT count(*) FROM record_revisions WHERE project_id IS NULL
			AND actor_id IS NULL AND reason IS NULL AND source_url IS NULL`

		if got := env.text(t, empty); got != "1" {
			t.Errorf("revisions with empty columns: %s, want 1", got)
		}

		identifier, subject := env.event(t)
		if want := "afakt.events._operator.project." + projectID; subject != want {
			t.Errorf("subject %s, want %s", subject, want)
		}

		env.wantDocument(t, identifier, `{"specversion":"1.0","id":"`+identifier+
			`","source":"urn:afakt:server","type":"dev.afakt.project.changed","time":"`+happened+
			`","data":{"kind":"project","id":"`+projectID+`","revision":1}}`)
	})
}

var errWork = errors.New("the work failed")

func TestRollback(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		err := env.handle.InTx(t.Context(), func(ctx context.Context) error {
			must(t, env.create(ctx, projectChange()))

			return errWork
		})
		if !errors.Is(err, errWork) {
			t.Fatalf("got %v, want %v", err, errWork)
		}

		env.wantRows(t, "0 0 0")
	})
}

// refused creates a record whose change the platform refuses, in a transaction
// whose own code goes on as if nothing had happened. Nothing may commit.
func (m module) refused(t *testing.T, change history.Change, want, rows string) error {
	t.Helper()

	var refusal error

	err := m.handle.InTx(t.Context(), func(ctx context.Context) error {
		refusal = m.create(ctx, change)

		return nil
	})
	if refusal == nil || !strings.Contains(refusal.Error(), want) || !errors.Is(err, refusal) {
		t.Fatalf("got %v and %v, want %s", refusal, err, want)
	}

	m.wantRows(t, rows)

	return refusal
}

func TestRefusedEvent(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		refuse := `CREATE TRIGGER refuse_messages BEFORE INSERT ON outbox_messages
			BEGIN SELECT RAISE(ABORT, 'no outbox today'); END`
		if env.postgres {
			refuse = `CREATE FUNCTION refuse_messages() RETURNS trigger LANGUAGE plpgsql AS $$
				BEGIN RAISE EXCEPTION 'no outbox today'; END $$;
				CREATE TRIGGER refuse_messages BEFORE INSERT ON outbox_messages
				FOR EACH ROW EXECUTE FUNCTION refuse_messages()`
		}

		must(t, env.execute(t, refuse))
		_ = env.refused(t, projectChange(), "no outbox today", "0 0 0")
	})
}

// The history refuses a second row for a revision.
func TestRefusedRevision(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		must(t, env.handle.InTx(t.Context(), func(ctx context.Context) error {
			return env.create(ctx, projectChange())
		}))

		_ = env.refused(t, projectChange(), "write revision", "1 1 1")
	})
}

// JSON has no year of five digits, so the event fails after the revision is written.
func TestEventWithoutDocument(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		change := projectChange()
		change.HappenedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)

		_ = env.refused(t, change, "prepare event", "0 0 0")
	})
}

func TestInvalidChange(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		change := projectChange()
		change.Revision = 0

		err := env.refused(t, change, "revision", "0 0 0")
		if !errors.Is(err, history.ErrInvalid) {
			t.Errorf("got %v, want %v", err, history.ErrInvalid)
		}
	})
}

func TestWithoutTransaction(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		err := events.RecordChange(t.Context(), env.handle, projectChange())
		if err == nil || !strings.Contains(err.Error(), "no transaction is open") {
			t.Errorf("got %v, want no transaction", err)
		}

		env.wantRows(t, "0 0 0")
	})
}

func TestHistoryIsAppendOnly(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		must(t, env.handle.InTx(t.Context(), func(ctx context.Context) error {
			return env.create(ctx, projectChange())
		}))

		const snapshot = "SELECT count(*) || ' ' || max(reason) FROM record_revisions"

		before := env.text(t, snapshot)
		attempts := appendOnlyAttempts(env.postgres)

		for _, attempt := range slices.Sorted(maps.Keys(attempts)) {
			err := env.execute(t, attempt)
			if err == nil || !strings.Contains(err.Error(), attempts[attempt]) {
				t.Errorf("%s: got %v, want %s", attempt, err, attempts[attempt])
			}
		}

		if after := env.text(t, snapshot); after != before {
			t.Errorf("history rows and reason: %s, want %s", after, before)
		}
	})
}

// appendOnlyAttempts are statements that would change or delete a revision, each
// with what the database says to it.
func appendOnlyAttempts(postgres bool) map[string]string {
	const (
		columns = `record_revisions (id, project_id, record_kind, record_id, revision,
			actor_kind, actor_id, happened_at, reason, changed_fields)`
		actor = `actor_kind, actor_id, happened_at, 'other', changed_fields`
		same  = `project_id, record_kind, record_id, revision, ` + actor
		rows  = " FROM record_revisions WHERE revision=1 LIMIT 1"
		newID = "'record_revision_01kc000000e008000000000009', "
	)

	const refused = "record_revisions is append-only"

	if !postgres {
		return map[string]string{
			"UPDATE record_revisions SET reason='other'":                           refused,
			"DELETE FROM record_revisions":                                         refused,
			"INSERT OR REPLACE INTO " + columns + " SELECT id, " + same + rows:     refused,
			"INSERT OR REPLACE INTO " + columns + " SELECT " + newID + same + rows: refused,
			// The same ID at another revision.
			"INSERT OR REPLACE INTO " + columns + " SELECT id, " +
				strings.Replace(same, "revision,", "revision+1,", 1) + rows: refused,
			// A rowid would be one more key that a new row could replace an old one by.
			"INSERT OR REPLACE INTO record_revisions (rowid, id) VALUES (1, 'x')": "rowid",
		}
	}

	const fresh = "'019b0000-0000-7000-8000-000000000009', "

	return map[string]string{
		"UPDATE record_revisions SET reason='other'": refused,
		"DELETE FROM record_revisions":               refused,
		"TRUNCATE record_revisions":                  refused,
		"INSERT INTO " + columns + " SELECT id, " + same + rows +
			" ON CONFLICT (id) DO UPDATE SET reason='other'": refused,
		"INSERT INTO " + columns + " SELECT id, " + same + rows:     "record_revisions_",
		"INSERT INTO " + columns + " SELECT " + fresh + same + rows: "record_revisions_record_id_revision_key",
	}
}

// A change without fields has an empty object, which the schema takes.
func TestFieldsAreAnObject(t *testing.T) {
	t.Parallel()

	onBoth(t, func(t *testing.T, env module) {
		t.Helper()

		change := projectChange()
		change.Fields = nil

		must(t, env.handle.InTx(t.Context(), func(ctx context.Context) error {
			return env.create(ctx, change)
		}))

		var fields map[string]string

		stored := env.text(t, "SELECT changed_fields FROM record_revisions")
		must(t, json.Unmarshal([]byte(stored), &fields))

		if fields == nil || len(fields) != 0 {
			t.Errorf("changed fields %s, want {}", stored)
		}
	})
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
