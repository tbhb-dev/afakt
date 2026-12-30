// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// AuditReader reads the audit log of secrets.
type AuditReader interface {
	// ReadSecretAudit returns the entries in the order in which they were written.
	ReadSecretAudit(ctx context.Context, query secret.AuditQuery) ([]secret.AuditRecord, error)
}

type auditLog interface {
	secrets.AuditLog
	AuditReader
}

// SecretAudit checks that entries only get added, hold no value, and come back
// in the order of writing.
func SecretAudit(t *testing.T, log auditLog, database *sql.DB) {
	t.Helper()

	var created secret.AuditEntry

	created.Event, created.SecretID = secret.Created, secret.NewID(time.Now(), idbytes.New())
	created.Version, created.Actor = 1, "first"

	granted := created
	granted.Event, granted.Actor = secret.Granted, ""
	granted.GrantID = secret.NewGrantID(time.Now(), idbytes.New())
	granted.Part, granted.Purpose = secret.LLMGateway, secret.ModelRequests
	granted.LaunchID = typeid.New("agent_launch", time.Now(), idbytes.New())

	loaded := granted // A load for an LLM profile, which has no launch.
	loaded.GrantID = secret.NewGrantID(time.Now(), idbytes.New())
	loaded.Purpose, loaded.LaunchID = secret.ProfileLoad, ""

	pulled := loaded // A pull of the private image, which has no launch either.
	pulled.GrantID = secret.NewGrantID(time.Now(), idbytes.New())
	pulled.Part, pulled.Purpose = secret.ImageRegistry, secret.ImagePull

	opened := loaded // A call of the forge port, which has no launch either.
	opened.GrantID = secret.NewGrantID(time.Now(), idbytes.New())
	opened.Part, opened.Purpose = secret.ForgePort, secret.PullRequests

	other := created
	other.SecretID, other.Actor = secret.NewID(time.Now(), idbytes.New()), "second"

	var everything secret.AuditQuery

	refuseValues(t, log, created, granted, loaded, pulled, opened)
	refuseLaunches(t, log, granted, created, loaded, pulled, opened)
	refuseMismatchedParts(t, log, loaded, pulled, opened)
	checkEntries(t, log, everything)
	checkCreation(t, log, created.SecretID, false)

	for _, entry := range []secret.AuditEntry{created, other, granted, loaded, pulled, opened} {
		must(t, log.AppendSecretAudit(t.Context(), entry))
	}

	checkCreation(t, log, created.SecretID, true)
	// The entries of other secrets don't explain this one.
	checkCreation(t, log, secret.NewID(time.Now(), idbytes.New()), false)

	// An entry with the same time as the first one, written last.
	execute(t, database, `INSERT INTO secret_audit_events
		(created_at, event, secret_id, version, actor)
		SELECT created_at, event, secret_id, version, 'last' FROM secret_audit_events
		WHERE actor='first'`)

	last := created
	last.Actor = "last"

	all := []secret.AuditEntry{created, other, granted, loaded, pulled, opened, last}
	records := checkEntries(t, log, everything, all...)
	checkQueries(t, log, created.SecretID, sharedTime(t, records),
		created, granted, loaded, pulled, opened, last)
	checkNoColumnHolds(t, database, madeUp)
	refuseChanges(t, database)
	checkEntries(t, log, everything, all...)
}

// sharedTime returns the time of the first and the last entry, which is one.
func sharedTime(t *testing.T, records []secret.AuditRecord) time.Time {
	t.Helper()

	var shared time.Time

	for _, record := range records {
		if record.Actor != "first" && record.Actor != "last" {
			continue
		}

		if record.At.IsZero() || (!shared.IsZero() && !record.At.Equal(shared)) {
			t.Fatalf("time of %s: %v, first at %v", record.Actor, record.At, shared)
		}

		shared = record.At
	}

	return shared
}

// checkQueries expects one secret's entries, which start at start.
func checkQueries(
	t *testing.T, log AuditReader, secretID string, start time.Time,
	want ...secret.AuditEntry,
) {
	t.Helper()

	var query, before secret.AuditQuery

	before.Until = start
	checkEntries(t, log, before)

	query.SecretID = secretID
	checkEntries(t, log, query, want...)

	query.From, query.Until = start, start.Add(time.Minute)
	checkEntries(t, log, query, want...)

	query.From, query.Until = query.Until, before.From
	checkEntries(t, log, query)
}

const madeUp = "sk-made-up-value-7f3a9c51d2e84b60a1c5"

// refuseValues puts a made-up value into each string of an entry. The log takes
// none of them.
func refuseValues(t *testing.T, log secrets.AuditLog, entries ...secret.AuditEntry) {
	t.Helper()

	for _, entry := range entries {
		fields := reflect.ValueOf(&entry).Elem()
		for index := range fields.NumField() {
			field := fields.Field(index)
			if field.Kind() != reflect.String {
				continue
			}

			kept := field.String()
			field.SetString(madeUp)

			if log.AppendSecretAudit(t.Context(), entry) == nil {
				t.Fatalf("%s took a value", fields.Type().Field(index).Name)
			}

			field.SetString(kept)
		}
	}
}

// refuseLaunches expects the database to take a launch only from, and always
// from, a grant for model requests.
func refuseLaunches(
	t *testing.T, log secrets.AuditLog, granted secret.AuditEntry, others ...secret.AuditEntry,
) {
	t.Helper()

	for index := range others {
		others[index].LaunchID = granted.LaunchID
	}

	granted.LaunchID = ""

	for _, entry := range append(others, granted) {
		err := log.AppendSecretAudit(t.Context(), entry)
		checkRefusal(t, err, "secret_audit_events_event_grant_check")
	}
}

// refuseMismatchedParts expects image-registry and image-pull to appear only together, and
// forge-port and pull-requests too.
func refuseMismatchedParts(
	t *testing.T, log secrets.AuditLog, loaded, pulled, opened secret.AuditEntry,
) {
	t.Helper()

	wrongLoad, wrongOpen := loaded, opened
	wrongLoad.Purpose, wrongOpen.Purpose = secret.PullRequests, secret.ProfileLoad
	loaded.Purpose, pulled.Purpose = secret.ImagePull, secret.ProfileLoad

	for _, entry := range []secret.AuditEntry{loaded, pulled, wrongLoad, wrongOpen} {
		err := log.AppendSecretAudit(t.Context(), entry)
		checkRefusal(t, err, "secret_audit_events_event_grant_check")
	}
}

func checkNoColumnHolds(t *testing.T, database *sql.DB, value string) {
	t.Helper()

	//nolint:unqueryvet // Every column, also one that a later migration adds.
	rows, err := database.QueryContext(t.Context(), "SELECT * FROM secret_audit_events")
	must(t, err)

	defer func() { must(t, rows.Close()) }()

	columns, err := rows.Columns()
	must(t, err)

	cells, pointers := make([]any, len(columns)), make([]any, len(columns))
	for index := range cells {
		pointers[index] = &cells[index]
	}

	count := 0

	for ; rows.Next(); count++ {
		must(t, rows.Scan(pointers...))

		for _, content := range cells {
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

func checkCreation(t *testing.T, log secrets.AuditLog, secretID string, want bool) {
	t.Helper()

	got, err := log.HasSecretCreation(t.Context(), secretID)
	must(t, err)

	if got != want {
		t.Fatalf("creation of %s: got %t", secretID, got)
	}
}

func checkEntries(
	t *testing.T, log AuditReader, query secret.AuditQuery, want ...secret.AuditEntry,
) []secret.AuditRecord {
	t.Helper()

	records, err := log.ReadSecretAudit(t.Context(), query)
	must(t, err)

	var got []secret.AuditEntry //nolint:prealloc // Nil without records, as want is.

	for _, record := range records {
		got = append(got, record.AuditEntry)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries: got %+v, want %+v", got, want)
	}

	return records
}
