// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// reporter is a test, or one run of a property.
type reporter interface {
	Helper()
	Context() context.Context
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
}

var _ reporter = testing.TB(nil)

func must(test reporter, err error) {
	test.Helper()

	if err != nil {
		test.Fatalf("%v", err)
	}
}

func wantError(test reporter, err, want error) {
	test.Helper()

	if !errors.Is(err, want) {
		test.Errorf("got %v, want %v", err, want)
	}
}

// wantText checks that a refusal of the database says why.
func wantText(test reporter, err error, want string) {
	test.Helper()

	if err == nil || !strings.Contains(err.Error(), want) {
		test.Errorf("got %v, want %q", err, want)
	}
}

// pool runs work with the pool, outside any transaction.
func (s server) pool(test reporter, work func(database.Querier) error) error {
	test.Helper()

	pool, err := s.handle.Querier(test.Context())
	if err != nil {
		test.Fatalf("%v", err)

		return nil // For the nil analyzer.
	}

	return work(pool)
}

// execute runs a statement outside any transaction.
func (s server) execute(test reporter, statement string) error {
	test.Helper()

	return s.pool(test, func(pool database.Querier) error {
		_, err := pool.ExecContext(test.Context(), statement)

		return err
	})
}

// text reads the one value of a query.
func (s server) text(test reporter, query string, args ...any) string {
	test.Helper()

	var found string

	must(test, s.pool(test, func(pool database.Querier) error {
		return pool.QueryRowContext(test.Context(), query, args...).Scan(&found)
	}))

	return found
}

// rows has the rows of the four tables, of the history and of the outbox.
func (s server) rows(test reporter) string {
	test.Helper()

	return s.text(test, `SELECT (SELECT count(*) FROM forge_connections) || ' ' ||
		(SELECT count(*) FROM forge_installations) || ' ' || (SELECT count(*) FROM integrations) || ' ' ||
		(SELECT count(*) FROM repositories) || ' ' || (SELECT count(*) FROM record_revisions) || ' ' ||
		(SELECT count(*) FROM outbox_messages)`)
}

// wantRows checks the counts of rows, in the order of rows.
func (s server) wantRows(test reporter, want string) {
	test.Helper()

	if got := s.rows(test); got != want {
		test.Errorf("rows %s, want %s", got, want)
	}
}

// stored is one revision of a record.
type stored struct {
	Project, Actor string
	Fields         map[string]string
}

// revision reads a record's revision from the history.
func (s server) revision(test reporter, kind history.Kind, recordID string, number int) stored {
	test.Helper()

	key, err := s.handle.ID(kind.IDPrefix(), recordID)
	must(test, err)

	const query = `SELECT project_id, actor_kind, changed_fields FROM record_revisions
		WHERE record_kind=$1 AND record_id=$2 AND revision=$3`

	var (
		found         stored
		owner         *string // NULL for a record of the server.
		changedFields string
	)

	must(test, s.pool(test, func(pool database.Querier) error {
		return pool.QueryRowContext(test.Context(), query, string(kind), key, number).
			Scan(&owner, &found.Actor, &changedFields)
	}))
	must(test, json.Unmarshal([]byte(changedFields), &found.Fields))

	if owner != nil {
		found.Project, err = s.handle.PublicID(history.Project.IDPrefix(), *owner)
		must(test, err)
	}

	return found
}

// wantEvents checks how many events the outbox has for a record. A record of the
// server has no project.
func (s server) wantEvents(
	test reporter, projectID string, kind history.Kind, recordID, want string,
) {
	test.Helper()

	var change history.Change

	change.ProjectID, change.Kind, change.RecordID = projectID, kind, recordID

	got := s.text(test, "SELECT count(*) FROM outbox_messages WHERE subject=$1", change.Subject())
	if got != want {
		test.Errorf("%s events of %s, want %s", got, change.Subject(), want)
	}
}

// refuseEvents makes the outbox refuse the events of one kind of record, until
// the returned function runs.
func (s server) refuseEvents(test reporter, postgres bool, kind history.Kind) func() {
	test.Helper()

	subject := "'afakt.events.%." + string(kind) + ".%'"
	create := []string{`CREATE TRIGGER refuse_messages BEFORE INSERT ON outbox_messages
		WHEN NEW.subject LIKE ` + subject + ` BEGIN SELECT RAISE(ABORT, 'no outbox today'); END`}
	drop := "DROP TRIGGER refuse_messages"

	if postgres {
		create = []string{
			`CREATE FUNCTION refuse_messages() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN RAISE EXCEPTION 'no outbox today'; END $$`,
			`CREATE TRIGGER refuse_messages BEFORE INSERT ON outbox_messages
			FOR EACH ROW WHEN (NEW.subject LIKE ` + subject + `) EXECUTE FUNCTION refuse_messages()`,
		}
		drop = "DROP FUNCTION refuse_messages CASCADE"
	}

	for _, statement := range create {
		must(test, s.execute(test, statement))
	}

	return func() {
		test.Helper()
		must(test, s.execute(test, drop))
	}
}
