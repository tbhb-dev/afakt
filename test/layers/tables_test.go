// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The rules of RFC 0018 (tbhb-dev/afakt#3008) that keep a module's tables private to
// it, M30, M31, and M53.

package layers_test

import (
	"fmt"
	"io/fs"
	"iter"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const (
	// sqlName is a table's name, optionally quoted and schema-qualified.
	sqlName      = "(?:[\"`\\[]?\\w+[\"`\\]]?\\.)?[\"`\\[]?\\w+[\"`\\]]?"
	platformOwns = "internal/platform"
	sqlFile      = ".sql"
)

var (
	migrationFile = regexp.MustCompile(`^(?:internal/modules/[^/]+/internal/store|` +
		`internal/platform(?:/.+)?)/migrate/(?:sqlite|postgresql)/[^/]+\.sql$`)
	moduleFile    = regexp.MustCompile(`^internal/modules/[^/]+/.+\.sql$`)
	migrationName = regexp.MustCompile(`^(\d{14})(?:_[a-z0-9]+)+\.sql$`)
	sqlNoise      = regexp.MustCompile(`(?s)'(?:''|[^'])*'|--[^\n]*|/\*.*?\*/`)
	createdTable  = regexp.MustCompile(`(?i)\b(?:CREATE(?:\s+(?:TEMP|TEMPORARY|UNLOGGED|` +
		`VIRTUAL))?\s+TABLE(?:\s+IF\s+NOT\s+EXISTS)?|ALTER\s+TABLE(?:\s+IF\s+EXISTS)?` +
		`(?:\s+ONLY)?\s+` + sqlName + `\s+RENAME\s+TO)\s+(` + sqlName + `)`)
	tablePlace = regexp.MustCompile(
		`(?i)\b(DELETE\s+FROM|FROM|JOIN|INTO|UPDATE|TABLE|REFERENCES|TRUNCATE|` +
			`CREATE\s[^;]*?\b(?:INDEX|TRIGGER)\b[^;]*?\bON)\s+(?:(?:IF\s+(?:NOT\s+)?EXISTS|ONLY|` +
			`TABLE|OR\s+(?:ROLLBACK|ABORT|REPLACE|FAIL|IGNORE))\s+)*`,
	)
	tableItem = regexp.MustCompile(`^\s*(` + sqlName + `|\()`)
	nextItem  = regexp.MustCompile(`(?i)^\s*(?:(?:AS\s+)?` + sqlName + `\s*)?,`)
	// No table follows these SQL phrases.
	noTable = regexp.MustCompile(
		`(?i)\b(?:(?:FOR|KEY|DO|ON|BEFORE|AFTER|OR)\s+UPDATE|DISTINCT\s+FROM)\b`,
	)
	withCTE = regexp.MustCompile(`(?i)\bWITH\s+(?:(RECURSIVE)\s+)?`)
	cteHead = regexp.MustCompile(`(?i)^\s*(` + sqlName + `)\s*(?:\([^()]*\)\s*)?` +
		`AS\s+(?:(?:NOT\s+)?MATERIALIZED\s+)?\(`)
)

// tables is what the migrations create, and what's wrong so far.
type tables struct {
	owners   map[string]string
	problems []string
}

func (all *tables) refuse(file string, line int, problem string) {
	all.problems = append(all.problems, fmt.Sprintf("%s:%d %s. See \"Tables in SQL\" in "+
		"RFC 0018", file, line, problem))
}

// use checks table positions, including comma-separated sources and truncation targets.
func (all *tables) use(file, owner, sql string) {
	sql = noTable.ReplaceAllStringFunc(sql, maskSQL)
	ctes := sqlCTEs(sql)

	for _, place := range tablePlace.FindAllStringSubmatchIndex(sql, -1) {
		keyword := strings.ToUpper(sql[place[2]:place[3]])
		source := keyword == "FROM" || keyword == "JOIN"

		for name, offset := range tableItems(sql, place[1], source || keyword == "TRUNCATE") {
			if source && !strings.Contains(name, ".") && ctes[bare(name)].contains(offset) {
				continue
			}

			all.useTable(file, owner, sql, offset, name, keyword)
		}
	}
}

func tableItems(sql string, start int, list bool) iter.Seq2[string, int] {
	return func(yield func(string, int) bool) {
		for offset := start; offset < len(sql); {
			item := tableItem.FindStringSubmatchIndex(sql[offset:])
			if item == nil {
				return
			}

			nameAt, end := offset+item[2], offset+item[3]
			name := sql[nameAt:end]

			if name == "(" {
				// The table position scan also visits the subquery itself.
				end += sqlScopeEnd(sql[end:])
				if end == len(sql) || sql[end] != ')' {
					return
				}

				end++
			} else if !yield(name, nameAt) {
				return
			}

			next := nextItem.FindStringIndex(sql[end:])
			if !list || next == nil {
				return
			}

			offset = end + next[1]
		}
	}
}

func (all *tables) useTable(file, owner, sql string, offset int, name, keyword string) {
	table := bare(name)
	theirs, known := all.owners[table]

	if !known || theirs == owner {
		return
	}

	rule := "M30"
	if keyword == "REFERENCES" {
		rule = "M53"
	}

	advice := "of the module " + theirs + ". Ask that module for its records"
	if theirs == platformOwns {
		advice = "of " + platformOwns + ". Only its packages have SQL for it"
	}

	all.refuse(file, 1+strings.Count(sql[:offset], "\n"),
		"uses the table "+table+", against "+rule+": it's a table "+advice)
}

type cteScopes [][2]int

func (scopes cteScopes) contains(offset int) bool {
	return slices.ContainsFunc(scopes, func(scope [2]int) bool {
		return scope[0] <= offset && offset < scope[1]
	})
}

// CTE names are visible within their query. Without RECURSIVE, each name
// comes into scope after its own definition.
func sqlCTEs(sql string) map[string]cteScopes {
	ctes := map[string]cteScopes{}

	for _, with := range withCTE.FindAllStringSubmatchIndex(sql, -1) {
		start := with[1]
		end := start + sqlScopeEnd(sql[start:])

		for offset := start; offset < end; {
			head := cteHead.FindStringSubmatchIndex(sql[offset:end])
			if head == nil {
				break
			}

			name := bare(sql[offset+head[2] : offset+head[3]])
			body := offset + head[1]
			after := body + sqlScopeEnd(sql[body:end]) + 1
			visible := after

			if with[2] >= 0 {
				visible = start
			}

			ctes[name] = append(ctes[name], [2]int{visible, end})
			rest := strings.TrimLeft(sql[min(after, end):end], " \t\r\n")

			if !strings.HasPrefix(rest, ",") {
				break
			}

			offset = end - len(rest) + 1
		}
	}

	return ctes
}

// sqlScopeEnd finds a query's closing parenthesis or semicolon, skipping nested groups.
func sqlScopeEnd(sql string) int {
	depth := 0

	for at, char := range sql {
		switch {
		case depth == 0 && (char == ')' || char == ';'):
			return at
		case char == '(':
			depth++
		case char == ')':
			depth--
		}
	}

	return len(sql)
}

// bare is a name without its schema and quotes.
func bare(name string) string {
	return strings.ToLower(strings.Trim(name[strings.LastIndex(name, ".")+1:], "\"`[]"))
}

// checkTables learns which migrations own each table before checking references.
func checkTables(repository fs.FS) ([]string, error) {
	names, err := sqlFiles(repository)
	if err != nil {
		return nil, err
	}

	all := tables{owners: map[string]string{}, problems: nil}
	texts, times := map[string]string{}, map[string]string{}

	for _, name := range names {
		data, err := fs.ReadFile(repository, name)
		if err != nil {
			return nil, fmt.Errorf("read SQL: %w", err)
		}

		texts[name] = sqlNoise.ReplaceAllStringFunc(string(data), maskSQL)
		if migrationFile.MatchString(name) {
			all.create(name, texts[name])
			all.checkName(repository, name, times)
		}
	}

	for name, sql := range texts {
		all.use(name, ownerOf(name), sql)
	}

	slices.Sort(all.problems)

	return slices.Compact(all.problems), nil
}

func sqlFiles(repository fs.FS) ([]string, error) {
	var names []string

	hasSQL := false
	walk := func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && skipped.MatchString(name):
			return fs.SkipDir
		case entry.IsDir() || path.Ext(name) != sqlFile:
			return nil
		}

		hasSQL = true

		if migrationFile.MatchString(name) || moduleFile.MatchString(name) {
			names = append(names, name)
		}

		return nil
	}

	err := fs.WalkDir(repository, "internal", walk)
	if err != nil {
		return nil, fmt.Errorf("find SQL files: %w", err)
	}

	if !hasSQL {
		return nil, errMissing
	}

	return names, nil
}

// maskSQL preserves line numbers when removing comments, strings, or SQL phrases.
func maskSQL(text string) string {
	return " " + strings.Repeat("\n", strings.Count(text, "\n"))
}

func ownerOf(file string) string {
	if strings.HasPrefix(file, platformOwns+"/") {
		return platformOwns
	}

	return strings.Split(file, "/")[2]
}

func (all *tables) create(name, text string) {
	for _, found := range createdTable.FindAllStringSubmatch(text, -1) {
		table, owner := bare(found[1]), ownerOf(name)

		if first, known := all.owners[table]; known && first != owner {
			all.refuse(name, 1, "creates the table "+table+", which "+first+" creates too, "+
				"against M30. A table belongs to one module")

			continue
		}

		all.owners[table] = owner
	}
}

// checkName is M31. times has the migration of each time that's taken.
func (all *tables) checkName(repository fs.FS, name string, times map[string]string) {
	file, folder := path.Base(name), path.Dir(path.Dir(name))

	parts := migrationName.FindStringSubmatch(file)
	if parts != nil {
		_, err := time.Parse("20060102150405", parts[1])
		if err != nil {
			parts = nil
		}
	}

	if parts == nil {
		all.refuse(name, 1, "isn't named YYYYMMDDHHMMSS_<snake_case>.sql, against M31")

		return
	}

	// The two databases share a migration's name, and so its time.
	first, taken := times[parts[1]]
	switch {
	case !taken:
		times[parts[1]] = name
	case path.Base(first) != file || path.Dir(path.Dir(first)) != folder:
		all.refuse(name, 1, "has the time of "+first+", against M31. Give it its own")
	}

	for _, database := range []string{"sqlite", "postgresql"} {
		info, err := fs.Stat(repository, path.Join(folder, database, file))
		if err != nil || info.IsDir() {
			all.refuse(name, 1, "has no file of its name in "+database+", against M31")
		}
	}
}

func TestTables(t *testing.T) {
	t.Parallel()

	problems, err := checkTables(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}

	for _, problem := range problems {
		t.Error(problem)
	}
}

// Where the planted files are, and what more than one case says.
const (
	ownStore    = "internal/modules/workloads/internal/store/"
	ownSQLite   = ownStore + "migrate/sqlite/"
	ownPostgres = ownStore + "migrate/postgresql/"
	ownRepo     = ownStore + "queries.sql"
	nextSQLite  = ownSQLite + "20261230130000_b.sql"
	nextTwin    = ownPostgres + "20261230130000_b.sql"
	secretsDir  = "internal/modules/secrets/"
	eventsDir   = "internal/platform/events/migrate/"
	usesSecrets = "uses the table secrets, against M30"
	misnamed    = "isn't named"
)

// threeOwners are the tables that each planted case adds its files to.
func threeOwners() map[string]string {
	const (
		secrets   = "CREATE TABLE secrets (id TEXT);"
		outbox    = "CREATE TABLE IF NOT EXISTS outbox_messages (id TEXT);"
		workloads = "-- +goose Up\nCREATE TABLE public.\"workloads\" (id TEXT);"
		first     = "20261230100000_s.sql"
		second    = "20261230110000_o.sql"
		third     = "20261230120000_a.sql"
	)

	return map[string]string{
		secretsDir + "internal/store/migrate/sqlite/" + first:     secrets,
		secretsDir + "internal/store/migrate/postgresql/" + first: secrets,
		eventsDir + "sqlite/" + second:                            outbox,
		eventsDir + "postgresql/" + second:                        outbox,
		ownSQLite + third:                                         workloads,
		ownPostgres + third:                                       workloads,
	}
}

func TestPlantedStatements(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ sql, want string }{
		{`SELECT * FROM workloads w JOIN workloads o ON 1`, ""},
		{`SELECT * FROM workloads w JOIN secrets s ON 1`, usesSecrets},
		{`SELECT * FROM workloads AS w, "secrets"`, usesSecrets},
		{`SELECT * FROM main.secrets`, usesSecrets},
		{"DELETE FROM -- comment\n secrets", usesSecrets},
		{`UPDATE OR IGNORE secrets SET a = 1`, usesSecrets},
		{`INSERT INTO outbox_messages (id) VALUES (?)`, "of internal/platform"},
		{`SELECT * FROM (SELECT id FROM workloads) AS w, secrets`, usesSecrets},
		{`SELECT 'it''s -- FROM secrets' FROM workloads`, ""},
		{`SELECT '--' FROM secrets`, usesSecrets},
		{`WITH RECURSIVE secrets(id) AS (
			SELECT id FROM workloads UNION ALL SELECT id FROM secrets
		), outbox_messages AS (SELECT id FROM secrets)
		SELECT * FROM secrets, outbox_messages`, ""},
		{`WITH secrets AS (SELECT id FROM secrets) SELECT id FROM secrets`, usesSecrets},
		{`WITH secrets AS (SELECT id FROM workloads) SELECT id FROM main.secrets`, usesSecrets},
		{`SELECT * FROM (WITH secrets AS (SELECT 1) SELECT * FROM secrets), secrets`, usesSecrets},
		{`WITH secrets AS (SELECT 1) SELECT * FROM secrets; SELECT * FROM secrets`, usesSecrets},
	} {
		onePlanted(t, map[string]string{ownRepo: test.sql}, test.want)
	}
}

// Each case is a migration of workloads in SQLite, with an empty one for PostgreSQL.
func TestPlantedMigrations(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ sql, want string }{
		{"CREATE TABLE a (w TEXT REFERENCES workloads (id));", ""},
		{"CREATE TABLE a (s TEXT REFERENCES secrets (id));", "uses the table secrets, against M53"},
		{"CREATE INDEX a ON workloads (id); /* FROM secrets */", ""},
		{"CREATE UNIQUE INDEX a ON secrets (id);", usesSecrets},
		{"CREATE TRIGGER a BEFORE UPDATE ON secrets BEGIN SELECT 1; END;", usesSecrets},
		{"CREATE TABLE secrets (id TEXT);", "creates the table secrets, which secrets creates too"},
		{"ALTER TABLE workloads RENAME TO secrets;", "which secrets creates too"},
	} {
		onePlanted(t, map[string]string{nextSQLite: test.sql, nextTwin: ""}, test.want)
	}

	// A renamed table stays its module's.
	renamed := map[string]string{nextSQLite: "ALTER TABLE workloads RENAME TO jobs;", nextTwin: ""}
	renamed[ownRepo] = "SELECT 1 FROM jobs"
	onePlanted(t, renamed, "")

	renamed[secretsDir+"queries.sql"] = "SELECT 1 FROM jobs"
	onePlanted(t, renamed, "of the module workloads")
}

// Each case is the name of a migration of workloads, in both databases.
func TestPlantedNames(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ file, want string }{
		{"20261230130000_add_b2.sql", ""},
		{"0001_b.sql", misnamed},
		{"20261232130000_b.sql", misnamed},
		{"20261230130000_AddB.sql", misnamed},
		{"20261230100000_b.sql", "has the time of " + secretsDir},
		{"20261230120000_b.sql", "has the time of " + ownStore},
	} {
		both := map[string]string{ownSQLite + test.file: "", ownPostgres + test.file: ""}
		onePlanted(t, both, test.want)
	}

	onePlanted(t, map[string]string{nextSQLite: ""}, "has no file of its name in postgresql")
	onePlanted(t, map[string]string{nextTwin: ""}, "has no file of its name in sqlite")
}

// onePlanted wants no problem from the files, or one that says want.
func onePlanted(t *testing.T, files map[string]string, want string) {
	t.Helper()

	repository := fstest.MapFS{}

	for _, planted := range []map[string]string{threeOwners(), files} {
		for name, text := range planted {
			repository[name] = &fstest.MapFile{
				Data:    []byte(text),
				Mode:    0,
				ModTime: time.Time{},
				Sys:     nil,
			}
		}
	}

	problems, err := checkTables(repository)
	if err != nil {
		t.Fatal(err)
	}

	got := strings.Join(problems, "\n")
	if (want == "") != (got == "") || !strings.Contains(got, want) {
		t.Errorf("%v: got %q, want %q", files, got, want)
	}
}
