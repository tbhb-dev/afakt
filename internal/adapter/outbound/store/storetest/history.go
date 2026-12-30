// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/history"
	"go.tbhb.dev/afakt/internal/domain/integration"
	"go.tbhb.dev/afakt/internal/domain/typeid"
)

// HistoryCoverage fails for a table with revisions that checkHistory doesn't
// compare with the history and the events.
func HistoryCoverage(t *testing.T, database *sql.DB, postgres bool) {
	t.Helper()

	covered := map[string]history.Kind{
		projectsTable:         history.Project,
		"forge_connections":   integration.ConnectionKind,
		"forge_installations": integration.InstallationKind,
		"integrations":        integration.IntegrationKind,
		"repositories":        integration.RepositoryKind,
	}
	// The history itself, and the tables that don't record theirs yet.
	without := []string{
		"record_revisions",
		"secrets",
		"llm_profiles",
		"workers",
		"workloads",
		"workload_starts",
	}
	query := `SELECT m.name FROM sqlite_master AS m JOIN pragma_table_info(m.name) AS c
		WHERE m.type='table' AND c.name='revision'`

	if postgres {
		query = `SELECT table_name FROM information_schema.columns
			WHERE column_name='revision' AND table_schema=current_schema()`
	}

	var tables []string

	each(t, database, query, func(scan scanner) error {
		var table string

		err := scan(&table)
		tables = append(tables, table)

		return err
	})

	if !slices.Contains(tables, projectsTable) {
		t.Fatalf("tables with a revision: %q", tables)
	}

	for _, table := range tables {
		kind, found := covered[table]

		switch {
		case found:
			checkHistory(t, database, table, kind)
		case !slices.Contains(without, table):
			t.Errorf("table %s has revisions, and checkHistory doesn't cover it", table)
		}
	}
}

// reporter is a test or a run of a property.
type reporter interface {
	Helper()
	Context() context.Context
	Fatalf(format string, args ...any)
}

type scanner = func(dest ...any) error

func each(test reporter, database *sql.DB, query string, row func(scanner) error) {
	test.Helper()

	rows, err := database.QueryContext(test.Context(), query)
	if err != nil {
		test.Fatalf("%s: %v", query, err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	for rows.Next() {
		err = row(rows.Scan)
		if err != nil {
			test.Fatalf("%s: %v", query, err)
		}
	}

	if rows.Err() != nil {
		test.Fatalf("%s: %v", query, rows.Err())
	}
}

// publicID takes an ID as either database keeps it.
func publicID(prefix, stored string) (string, error) {
	identifier, err := typeid.Parse(prefix, stored)
	if err == nil {
		return identifier, nil
	}

	identifier, err = typeid.FromUUID(prefix, stored)
	if err != nil {
		return "", fmt.Errorf("ID %q: %w", stored, err)
	}

	return identifier, nil
}

// revision is what an event has to match in the history.
type revision struct {
	project  string
	happened time.Time
}

// checkHistory expects each record of the table at revision n to have the history
// rows 1 to n, one event for each of them, and no others of its kind.
func checkHistory(test reporter, database *sql.DB, table string, kind history.Kind) {
	test.Helper()

	want := map[string][]uint64{}

	each(test, database, "SELECT id, revision FROM "+table, func(scan scanner) error {
		var (
			key    string
			latest uint64
		)

		err := scan(&key, &latest)
		identifier, idErr := publicID(kind.IDPrefix(), key)

		for number := range latest {
			want[identifier] = append(want[identifier], number+1)
		}

		return errors.Join(err, idErr)
	})

	rows, stored := historyRows(test, database, kind)
	events := eventRevisions(test, database, kind, rows)

	if !maps.EqualFunc(stored, want, slices.Equal) || !maps.EqualFunc(events, want, slices.Equal) {
		test.Fatalf(
			"revisions of %s: the history has %v, the events %v, want %v",
			table,
			stored,
			events,
			want,
		)
	}
}

// historyRows reads the history of one kind of record.
func historyRows(
	test reporter, database *sql.DB, kind history.Kind,
) (map[string]revision, map[string][]uint64) {
	test.Helper()

	rows, numbers := map[string]revision{}, map[string][]uint64{}
	query := `SELECT record_id, revision, project_id, happened_at FROM record_revisions
		WHERE record_kind='` + string(kind) + "' ORDER BY revision"

	each(test, database, query, func(scan scanner) error {
		var (
			key      string
			number   uint64
			owner    sql.NullString
			happened any
			row      revision
		)

		err := scan(&key, &number, &owner, &happened)
		identifier, idErr := publicID(kind.IDPrefix(), key)

		var ownerErr, timeErr error

		if owner.Valid {
			row.project, ownerErr = publicID("project", owner.String)
		}

		switch happened := happened.(type) {
		case time.Time:
			row.happened = happened
		case string:
			row.happened, timeErr = time.Parse(time.RFC3339Nano, happened)
		}

		rows[fmt.Sprint(identifier, number)] = row
		numbers[identifier] = append(numbers[identifier], number)

		return errors.Join(err, idErr, ownerErr, timeErr)
	})

	return rows, numbers
}

// eventRevisions checks each event of one kind, and returns the revisions that
// have an event.
func eventRevisions(
	test reporter, database *sql.DB, kind history.Kind, rows map[string]revision,
) map[string][]uint64 {
	test.Helper()

	numbers := map[string][]uint64{}

	each(
		test,
		database,
		"SELECT id, subject, event_document FROM outbox_messages",
		func(scan scanner) error {
			var message outboxMessage

			err := scan(&message.id, &message.subject, &message.document)
			if err == nil && message.kind(test) == kind {
				identifier, number := checkEvent(test, message, rows)
				numbers[identifier] = append(numbers[identifier], number)
				slices.Sort(numbers[identifier])
			}

			return err
		},
	)

	return numbers
}

// outboxMessage is a row of the outbox.
type outboxMessage struct{ id, subject, document string }

// named is what an event says about itself.
type named struct {
	Time time.Time `json:"time"`
	Data struct {
		Kind     history.Kind `json:"kind"`
		ID       string       `json:"id"`
		Revision uint64       `json:"revision"`
	} `json:"data"`
}

func (m outboxMessage) parse(test reporter, into any) {
	test.Helper()

	err := json.Unmarshal([]byte(m.document), into)
	if err != nil {
		test.Fatalf("event %s: %v", m.document, err)
	}
}

func (m outboxMessage) kind(test reporter) history.Kind {
	test.Helper()

	var event named

	m.parse(test, &event)

	return event.Data.Kind
}

// checkEvent compares an event with the envelope and with its row of the history.
func checkEvent(test reporter, message outboxMessage, rows map[string]revision) (string, uint64) {
	test.Helper()

	var (
		said  named
		event map[string]any
	)

	message.parse(test, &said)
	message.parse(test, &event)

	data := said.Data
	row := rows[fmt.Sprint(data.ID, data.Revision)]

	var change history.Change

	change.Kind, change.RecordID, change.ProjectID = said.Data.Kind, data.ID, row.project
	envelope := fmt.Sprintf(`{"specversion":"1.0","id":%q,"source":"urn:afakt:server",
		"type":"dev.afakt.%s.changed","time":%q,"data":{"kind":%q,"id":%q,"revision":%d}}`,
		message.id, change.Kind, event["time"], change.Kind, data.ID, data.Revision)

	want := envelopeOf(test, envelope, row.project)
	if !reflect.DeepEqual(event, want) || message.subject != change.Subject() ||
		!said.Time.Equal(row.happened) {
		test.Fatalf("event on %s at %v: %v, want %v on %s",
			message.subject, row.happened, event, want, change.Subject())
	}

	return data.ID, data.Revision
}

// envelopeOf is the event that the envelope's text stands for, with the project
// if the record has one.
func envelopeOf(test reporter, text, owner string) map[string]any {
	test.Helper()

	event := map[string]any{}

	err := json.Unmarshal([]byte(text), &event)
	if err != nil {
		test.Fatalf("envelope %s: %v", text, err)
	}

	if owner != "" {
		event["afaktproject"] = owner
	}

	return event
}
