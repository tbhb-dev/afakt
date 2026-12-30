// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package events_test

// counts has the rows of the three tables that a new project adds to.
func counts(t *testing.T, database *sql.DB) string {
	t.Helper()

	var found string

	const query = `SELECT (SELECT count(*) FROM projects) || ' ' ||
		(SELECT count(*) FROM record_revisions) || ' ' || (SELECT count(*) FROM outbox_messages)`

	must(t, database.QueryRowContext(t.Context(), query).Scan(&found))

	return found
}

// checkRefusedEvent makes the last of the three writes fail.
func checkRefusedEvent(t *testing.T, store ProjectStore, database *sql.DB, postgres bool) {
	t.Helper()

	refuse := `CREATE TRIGGER refuse_messages BEFORE INSERT ON outbox_messages
		BEGIN SELECT RAISE(ABORT, 'no outbox today'); END`
	allow := "DROP TRIGGER refuse_messages"

	if postgres {
		refuse = `CREATE FUNCTION refuse_messages() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN RAISE EXCEPTION 'no outbox today'; END $$;
			CREATE TRIGGER refuse_messages BEFORE INSERT ON outbox_messages
			FOR EACH ROW EXECUTE FUNCTION refuse_messages()`
		allow = "DROP TRIGGER refuse_messages ON outbox_messages; DROP FUNCTION refuse_messages()"
	}

	before := counts(t, database)

	execute(t, database, refuse)

	_, err := store.InsertProject(t.Context(), "refused", operator())
	checkRefusal(t, err, "no outbox today")
	execute(t, database, allow)

	if after := counts(t, database); after != before {
		t.Fatalf("rows %s after a refused event, want %s", after, before)
	}
}

// checkAppendOnly tries to change and delete history rows.
func checkAppendOnly(t *testing.T, database *sql.DB, postgres bool) {
	t.Helper()

	const (
		columns = `record_revisions (id, project_id, record_kind, record_id, revision,
			actor_kind, happened_at, reason, changed_fields)`
		same  = `project_id, record_kind, record_id, revision, actor_kind, happened_at, 'other', changed_fields`
		rows  = " FROM record_revisions WHERE revision=1 LIMIT 1"
		newID = "'record_revision_01kc000000e008000000000009', "
	)

	const refused = "record_revisions is append-only"

	attempts := map[string]string{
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

	if postgres {
		fresh := strings.Replace(
			newID,
			"record_revision_01kc000000e008000000000009",
			"019b0000-0000-7000-8000-000000000009",
			1,
		)
		attempts = map[string]string{
			"UPDATE record_revisions SET reason='other'": refused,
			"DELETE FROM record_revisions":               refused,
			"TRUNCATE record_revisions":                  refused,
			"INSERT INTO " + columns + " SELECT id, " + same + rows +
				" ON CONFLICT (id) DO UPDATE SET reason='other'": refused,
			"INSERT INTO " + columns + " SELECT id, " + same + rows:     "record_revisions_",
			"INSERT INTO " + columns + " SELECT " + fresh + same + rows: "record_revisions_record_id_revision_key",
		}
	}

	const snapshot = "SELECT count(*) || ' ' || count(reason) FROM record_revisions"

	var before, after string

	must(t, database.QueryRowContext(t.Context(), snapshot).Scan(&before))

	for attempt, want := range attempts {
		_, err := database.ExecContext(t.Context(), attempt)
		checkRefusal(t, err, want)
	}

	must(t, database.QueryRowContext(t.Context(), snapshot).Scan(&after))

	if after != before {
		t.Fatalf("history rows and reasons: %s, want %s", after, before)
	}
}
