// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/typeid"
)

type auditLog interface {
	port.SecretAuditLog
	port.SecretAuditReader
}

// SecretAudit checks that entries only get added, hold no value, and come back
// in the order of writing.
func SecretAudit(t *testing.T, log auditLog, database *sql.DB) {
	t.Helper()

	ctx := t.Context()

	var created secret.AuditEntry

	created.Event, created.SecretID = secret.Created, secret.NewID(time.Now())
	created.Version, created.Actor = 1, "first"

	granted := created
	granted.Event, granted.Actor, granted.GrantID = secret.Granted, "", secret.NewGrantID(time.Now())
	granted.Part, granted.Purpose = secret.LLMGateway, secret.ModelRequests
	granted.LaunchID = typeid.New("agent_launch", time.Now())

	other := created
	other.SecretID, other.Actor = secret.NewID(time.Now()), "second"

	refuseValues(t, log, created, granted)
	checkEntries(t, log, secret.AuditQuery{})
	checkCreation(t, log, created.SecretID, false)

	for _, entry := range []secret.AuditEntry{created, other, granted} {
		must(t, log.AppendSecretAudit(ctx, entry))
	}

	checkCreation(t, log, created.SecretID, true)

	// An entry with the same time as the first one, written last.
	execute(t, database, `INSERT INTO secret_audit_events (created_at, event, secret_id, version, actor)
		SELECT created_at, event, secret_id, version, 'last' FROM secret_audit_events
		WHERE actor='first'`)

	last := created
	last.Actor = "last"

	var start time.Time

	for _, record := range checkEntries(t, log, secret.AuditQuery{}, created, other, granted, last) {
		if record.Actor != "first" && record.Actor != "last" {
			continue
		}

		if record.At.IsZero() || (!start.IsZero() && !record.At.Equal(start)) {
			t.Fatalf("time of %s: %v, first at %v", record.Actor, record.At, start)
		}

		start = record.At
	}

	end := start.Add(time.Minute)

	var query secret.AuditQuery

	query.SecretID = created.SecretID
	checkEntries(t, log, query, created, granted, last)

	query.From, query.Until = start, end
	checkEntries(t, log, query, created, granted, last)

	query.From = end
	query.Until = time.Time{}
	checkEntries(t, log, query)

	query.SecretID, query.From, query.Until = "", time.Time{}, start
	checkEntries(t, log, query)

	checkNoColumnHolds(t, database, madeUpSecret)
	refuseChanges(t, database)
	checkEntries(t, log, secret.AuditQuery{}, created, other, granted, last)
}

const madeUpSecret = "sk-made-up-value-7f3a9c51d2e84b60a1c5"

// refuseValues puts a made-up value into each string of an entry. The log takes
// none of them.
func refuseValues(t *testing.T, log port.SecretAuditLog, entries ...secret.AuditEntry) {
	t.Helper()

	for _, entry := range entries {
		fields := reflect.ValueOf(&entry).Elem()
		for index := range fields.NumField() {
			field := fields.Field(index)
			if field.Kind() != reflect.String {
				continue
			}

			kept := field.String()
			field.SetString(madeUpSecret)

			if log.AppendSecretAudit(t.Context(), entry) == nil {
				t.Fatalf("%s took a value", fields.Type().Field(index).Name)
			}

			field.SetString(kept)
		}
	}
}

func checkNoColumnHolds(t *testing.T, database *sql.DB, value string) {
	t.Helper()

	rows, err := database.QueryContext(t.Context(), "SELECT * FROM secret_audit_events")
	must(t, err)

	defer func() { must(t, rows.Close()) }()

	columns, err := rows.Columns()
	must(t, err)

	cells := make([]any, len(columns))
	for index := range cells {
		cells[index] = new(any)
	}

	count := 0

	for ; rows.Next(); count++ {
		must(t, rows.Scan(cells...))

		for _, cell := range cells {
			content := *cell.(*any) //nolint:forcetypeassert // The cells made above.
			if raw, ok := content.([]byte); ok {
				content = string(raw)
			}

			if strings.Contains(fmt.Sprint(content), value) {
				t.Fatalf("a column of %v holds the value: %v", columns, content)
			}
		}
	}

	must(t, rows.Err())

	if count == 0 {
		t.Fatal("no entries to search")
	}
}

func refuseChanges(t *testing.T, database *sql.DB) {
	t.Helper()

	for _, statement := range []string{
		"UPDATE secret_audit_events SET version=2", "DELETE FROM secret_audit_events",
	} {
		_, err := database.ExecContext(t.Context(), statement)
		checkRefusal(t, err, "append-only")
	}
}

func checkCreation(t *testing.T, log port.SecretAuditLog, id string, want bool) {
	t.Helper()

	got, err := log.HasSecretCreation(t.Context(), id)
	must(t, err)

	if got != want {
		t.Fatalf("creation of %s: got %t", id, got)
	}
}

func checkEntries(
	t *testing.T, log port.SecretAuditReader, query secret.AuditQuery, want ...secret.AuditEntry,
) []secret.AuditRecord {
	t.Helper()

	records, err := log.ReadSecretAudit(t.Context(), query)
	must(t, err)

	var got []secret.AuditEntry
	for _, record := range records {
		got = append(got, record.AuditEntry)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries: got %+v, want %+v", got, want)
	}

	return records
}
