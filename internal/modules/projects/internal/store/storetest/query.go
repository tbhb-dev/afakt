// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/platform/database"
)

var errWork = errors.New("the work failed")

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

// wantText checks that a refusal says why.
func wantText(test reporter, err error, want string) {
	test.Helper()

	if err == nil || !strings.Contains(err.Error(), want) {
		test.Errorf("got %v, want %q", err, want)
	}
}

// pool runs work with the pool, outside any transaction.
func (s server) pool(test reporter, work func(database.Querier) error) error {
	test.Helper()

	querier, err := s.handle.Querier(test.Context())
	if err != nil {
		test.Fatalf("%v", err)

		return nil // For the nil analyzer.
	}

	return work(querier)
}

// execute runs a statement outside any transaction.
func (s server) execute(test reporter, statement string) error {
	test.Helper()

	return s.pool(test, func(querier database.Querier) error {
		_, err := querier.ExecContext(test.Context(), statement)

		return err
	})
}

// text reads the one value of a query.
func (s server) text(test reporter, query string) string {
	test.Helper()

	var found string

	must(test, s.pool(test, func(querier database.Querier) error {
		return querier.QueryRowContext(test.Context(), query).Scan(&found)
	}))

	return found
}

// rows reads the two columns of each row of a query.
func (s server) rows(test reporter, query string) [][2]string {
	test.Helper()

	var found [][2]string

	must(test, s.pool(test, func(querier database.Querier) error {
		rows, err := querier.QueryContext(test.Context(), query)
		if err != nil {
			return fmt.Errorf("query: %w", err)
		}

		defer func() { _ = rows.Close() }()

		for rows.Next() {
			var row [2]string

			err = rows.Scan(&row[0], &row[1])
			if err != nil {
				return fmt.Errorf("scan: %w", err)
			}

			found = append(found, row)
		}

		return rows.Err()
	}))

	return found
}

// wantRows checks the rows of the projects, the history, and the outbox.
func (w world) wantRows(test reporter, want string) {
	test.Helper()

	got := w.first.text(test, `SELECT (SELECT count(*) FROM projects) || ' ' ||
		(SELECT count(*) FROM record_revisions) || ' ' || (SELECT count(*) FROM outbox_messages)`)
	if got != want {
		test.Fatalf("projects, revisions, and events: %s, want %s", got, want)
	}
}

// publicID takes a project's ID as the database keeps it.
func (w world) publicID(test reporter, stored string) string {
	test.Helper()

	identifier, err := w.first.handle.PublicID("project", stored)
	must(test, err)

	return identifier
}

// said is what an event says about its record.
type said struct {
	Type string `json:"type"`
	Data struct {
		ID       string `json:"id"`
		Revision uint64 `json:"revision"`
	} `json:"data"`
}

// wantHistory expects each project at revision n to have the history rows 1 to n, one
// event for each of them on the project's subject, and no others.
func (w world) wantHistory(test reporter) {
	test.Helper()

	var want []string

	for _, row := range w.first.rows(test, "SELECT id, revision FROM projects") {
		latest, err := strconv.Atoi(row[1])
		must(test, err)

		for number := range latest {
			want = append(want, w.publicID(test, row[0])+" "+strconv.Itoa(number+1))
		}
	}

	stored := make([]string, 0, len(want))
	told := make([]string, 0, len(want))

	const revisions = `SELECT record_id, revision FROM record_revisions
		WHERE record_kind='project' AND record_id=project_id`

	for _, row := range w.first.rows(test, revisions) {
		stored = append(stored, w.publicID(test, row[0])+" "+row[1])
	}

	const events = "SELECT subject, event_document FROM outbox_messages"

	for _, row := range w.first.rows(test, events) {
		var event said

		must(test, json.Unmarshal([]byte(row[1]), &event))

		subject := "afakt.events." + event.Data.ID + ".project." + event.Data.ID
		if row[0] != subject || event.Type != "dev.afakt.project.changed" {
			test.Errorf("event %s on %s", row[1], row[0])
		}

		told = append(told, fmt.Sprintf("%s %d", event.Data.ID, event.Data.Revision))
	}

	slices.Sort(want)
	slices.Sort(stored)
	slices.Sort(told)

	if !slices.Equal(stored, want) || !slices.Equal(told, want) {
		test.Errorf("the history has %v, the events %v, want %v", stored, told, want)
	}
}

func (w world) read(test reporter, ref string) projects.Project {
	test.Helper()

	got, err := w.first.store.ReadProject(test.Context(), ref)
	must(test, err)

	return got
}
