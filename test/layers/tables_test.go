// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The rules of RFC 0018 (tbhb-dev/afakt#3008) that keep a module's tables private to
// it, M30, M31, and M53. The compiler can't see into a string of SQL.

package layers_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const (
	// sqlName is a table's name, with its schema and quotes if it has them.
	sqlName = "(?:[\"`\\[]?\\w+[\"`\\]]?\\.)?[\"`\\[]?\\w+[\"`\\]]?"
	// computed stands in a string for a part that the program puts in.
	computed     = "\x00"
	platformOwns = "internal/platform"
	sqlFile      = ".sql"
	// tablePlace is each place where SQL expects a table, or a list of them.
	tablePlace = `\b(?:FROM|JOIN|INTO|UPDATE|TABLE|REFERENCES|TRUNCATE|` +
		`CREATE\s[^;]*?\b(?:INDEX|TRIGGER)\b[^;]*?\bON)\s+(?:(?:IF\s+(?:NOT\s+)?EXISTS|ONLY|` +
		`TABLE|OR\s+(?:ROLLBACK|ABORT|REPLACE|FAIL|IGNORE))\s+)*(` + sqlName +
		`(?:(?:\s+(?:(?:AS|as)\s+)?\w+)?\s*,\s*` + sqlName + `)*)`
)

var (
	// migrationFile is a file of goose, and whose it is.
	migrationFile = regexp.MustCompile(`^(?:internal/modules/([^/]+)/internal/store|` +
		`internal/platform(?:/.+)?)/migrate/(?:sqlite|postgresql)/[^/]+\.sql$`)
	moduleFile    = regexp.MustCompile(`^internal/modules/.*\.(?:go|sql)$`)
	migrationName = regexp.MustCompile(`^(\d{14})(?:_[a-z0-9]+)+\.sql$`)
	sqlComment    = regexp.MustCompile(`--[^\n]*|/\*(?s:.*?)\*/`)
	createdTable  = regexp.MustCompile(`(?i)\b(?:CREATE(?:\s+(?:TEMP|TEMPORARY|UNLOGGED|` +
		`VIRTUAL))?\s+TABLE(?:\s+IF\s+NOT\s+EXISTS)?|ALTER\s+TABLE(?:\s+IF\s+EXISTS)?` +
		`(?:\s+ONLY)?\s+` + sqlName + `\s+RENAME\s+TO)\s+(` + sqlName + `)`)
	// inFiles finds the tables in a .sql file. In Go, only SQL in capitals counts, because
	// error messages say "from secrets".
	inFiles = regexp.MustCompile(`(?i)` + tablePlace)
	inCode  = regexp.MustCompile(tablePlace)
	// builtName is a name that isn't written out, again only in capitals.
	builtName = regexp.MustCompile(`\b(?:FROM|JOIN|INTO|UPDATE|TABLE|REFERENCES|TRUNCATE)\s+` +
		`(?:(?:IF\s+(?:NOT\s+)?EXISTS|ONLY|OR\s+[A-Z]+)\s+)*(?:` + sqlName + `\s*,\s*)*` +
		`(?:\w+\.)?["\x60\[]?[\x00%]`)
	// noTable has one of those words where no table follows it.
	noTable = regexp.MustCompile(`(?i)\b(?:(?:FOR|KEY|DO|ON|BEFORE|AFTER|OR)\s+UPDATE|` +
		`DISTINCT\s+FROM)\b`)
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

// use refuses each table in a text that isn't its owner's.
func (all *tables) use(places *regexp.Regexp, file string, line int, owner, text string) {
	text = noTable.ReplaceAllString(text, " ")

	for _, found := range places.FindAllStringSubmatchIndex(text, -1) {
		rule := "M30"
		if strings.HasPrefix(strings.ToUpper(text[found[0]:]), "REFERENCES") {
			rule = "M53"
		}

		for item := range strings.SplitSeq(text[found[2]:found[3]], ",") {
			table := bare(strings.Fields(item)[0])

			theirs, known := all.owners[table]
			if !known || theirs == owner {
				continue
			}

			advice := "of the module " + theirs + ". Ask that module for its records"
			if theirs == platformOwns {
				advice = "of " + platformOwns + ". Only its packages have SQL for it"
			}

			all.refuse(file, line+strings.Count(text[:found[0]], "\n"),
				"uses the table "+table+", against "+rule+": it's a table "+advice)
		}
	}
}

// bare is a name without its schema and quotes.
func bare(name string) string {
	return strings.ToLower(strings.Trim(name[strings.LastIndex(name, ".")+1:], "\"`[]"))
}

// checkTables returns what breaks M30, M31, or M53.
func checkTables(repository fs.FS) ([]string, error) {
	migrations, folders, err := tableFiles(repository)
	if err != nil {
		return nil, err
	}

	all := &tables{owners: map[string]string{}, problems: nil}

	err = all.migrations(repository, migrations)
	if err != nil {
		return nil, err
	}

	for _, names := range folders {
		err = all.packageFiles(repository, names)
		if err != nil {
			return nil, err
		}
	}

	slices.Sort(all.problems)

	return slices.Compact(all.problems), nil
}

// tableFiles returns the migrations, and the Go and other SQL files of each folder of a
// module.
func tableFiles(repository fs.FS) ([]string, map[string][]string, error) {
	var migrations []string

	folders, sql := map[string][]string{}, false

	walk := func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && skipped.MatchString(name):
			return fs.SkipDir
		case migrationFile.MatchString(name):
			migrations = append(migrations, name)
		case moduleFile.MatchString(name):
			folders[path.Dir(name)] = append(folders[path.Dir(name)], name)
		}

		sql = sql || path.Ext(name) == sqlFile

		return nil
	}

	err := fs.WalkDir(repository, "internal", walk)
	// A test that reads no SQL would pass.
	if err == nil && !sql {
		err = errMissing
	}

	return migrations, folders, err
}

// migrations learns who has which table, and then checks each file.
func (all *tables) migrations(repository fs.FS, names []string) error {
	texts, times := map[string]string{}, map[string]string{}

	for _, name := range names {
		data, err := fs.ReadFile(repository, name)
		if err != nil {
			return fmt.Errorf("read a migration: %w", err)
		}

		texts[name] = withoutComments(string(data))

		all.create(name, texts[name])
		all.checkName(repository, name, times)
	}

	for _, name := range names {
		all.use(inFiles, name, 1, ownerOf(name), texts[name])
	}

	return nil
}

// withoutComments keeps the lines of the comments.
func withoutComments(text string) string {
	return sqlComment.ReplaceAllStringFunc(text, func(comment string) string {
		return " " + strings.Repeat("\n", strings.Count(comment, "\n"))
	})
}

func ownerOf(migration string) string {
	if module := migrationFile.FindStringSubmatch(migration)[1]; module != "" {
		return module
	}

	return platformOwns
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
		_, err := fs.Stat(repository, path.Join(folder, database, file))
		if err != nil {
			all.refuse(name, 1, "has no file of its name in "+database+", against M31")
		}
	}
}

// packageFiles checks the Go files of one folder of a module, and its SQL files that
// aren't migrations.
func (all *tables) packageFiles(repository fs.FS, names []string) error {
	files, constants := []source{}, map[string]ast.Expr{}

	for _, name := range names {
		if path.Ext(name) == sqlFile {
			data, err := fs.ReadFile(repository, name)
			if err != nil {
				return fmt.Errorf("read a file with SQL: %w", err)
			}

			all.use(inFiles, name, 1, moduleOf(name), withoutComments(string(data)))

			continue
		}

		file, err := parse(repository, name)
		if err != nil {
			return err
		}

		files = append(files, file)

		ast.Inspect(file.code, func(node ast.Node) bool {
			if declared, ok := node.(*ast.GenDecl); ok && declared.Tok == token.CONST {
				addConstants(declared, constants)
			}

			return true
		})
	}

	for _, file := range files {
		inStrings(file.code, constants, func(at token.Pos, text string) {
			all.statement(file.name, file.lines.Position(at).Line, text)
		})
	}

	return nil
}

func addConstants(declared *ast.GenDecl, constants map[string]ast.Expr) {
	for _, spec := range declared.Specs {
		if value, ok := spec.(*ast.ValueSpec); ok {
			for i := range min(len(value.Names), len(value.Values)) {
				constants[value.Names[i].Name] = value.Values[i]
			}
		}
	}
}

// statement checks a string of a module's Go file.
func (all *tables) statement(file string, line int, text string) {
	text = sqlComment.ReplaceAllString(text, " ")

	if builtName.MatchString(noTable.ReplaceAllString(text, " ")) {
		all.refuse(file, line, "puts a table's name together, against M30. SQL takes it only "+
			"from a constant")
	}

	all.use(inCode, file, line, moduleOf(file), text)
}

// moduleOf is the third part of internal/modules/<module>/.
func moduleOf(file string) string {
	return strings.Split(file, "/")[2]
}

// inStrings calls found with each string in a file, with strings joined by + as one.
func inStrings(code ast.Node, constants map[string]ast.Expr, found func(token.Pos, string)) {
	var visit func(ast.Node) bool

	visit = func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.BasicLit:
		case *ast.BinaryExpr:
			if node.Op != token.ADD {
				return true
			}
		default:
			return true
		}

		var text strings.Builder

		for _, part := range joined(node) {
			value := constant(part, constants, 0)
			text.WriteString(value)

			// A call that's one of the parts can have strings of its own.
			if strings.Contains(value, computed) {
				ast.Inspect(part, visit)
			}
		}

		found(node.Pos(), text.String())

		return false
	}

	ast.Inspect(code, visit)
}

// joined are the parts that + joins into an expression.
func joined(node ast.Node) []ast.Node {
	switch node := node.(type) {
	case *ast.ParenExpr:
		return joined(node.X)
	case *ast.BinaryExpr:
		if node.Op == token.ADD {
			return append(joined(node.X), joined(node.Y)...)
		}
	}

	return []ast.Node{node}
}

// constant is what a part says, or computed if only the running program knows.
func constant(node ast.Node, constants map[string]ast.Expr, depth int) string {
	const deepest = 10 // Constants that name each other don't compile.

	switch node := node.(type) {
	case *ast.BasicLit:
		text, err := strconv.Unquote(node.Value)
		if err == nil && node.Kind == token.STRING {
			return text
		}

		return node.Value
	case *ast.Ident:
		if value, ok := constants[node.Name]; ok && depth < deepest {
			var text strings.Builder

			for _, part := range joined(value) {
				text.WriteString(constant(part, constants, depth+1))
			}

			return text.String()
		}
	}

	return computed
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
	ownRepo     = ownStore + "workload_repo.go"
	nextSQLite  = ownSQLite + "20261230130000_b.sql"
	nextTwin    = ownPostgres + "20261230130000_b.sql"
	secretsDir  = "internal/modules/secrets/"
	eventsDir   = "internal/platform/events/migrate/"
	usesSecrets = "uses the table secrets, against M30"
	builds      = "puts a table's name together"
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

// Each case is a Go file of workloads, after its package clause.
func TestPlantedStatements(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ code, want string }{
		{`const q = "SELECT * FROM workloads w JOIN workloads o ON 1"`, ""},
		{`const q = "SELECT * FROM workloads w JOIN secrets s ON 1"`, usesSecrets},
		{`const q = "SELECT * FROM " + "workloads, " + "secrets"`, usesSecrets},
		{"const q = `SELECT * FROM workloads as w, \"secrets\"`", usesSecrets},
		{"const q = `SELECT * FROM main.secrets`", usesSecrets},
		{"const q = `DELETE FROM -- c\n secrets`", usesSecrets},
		{`const q = "UPDATE OR IGNORE secrets SET a = 1"`, usesSecrets},
		{`const q = "INSERT INTO outbox_messages (id) VALUES (?)"`, "of internal/platform"},
		{`var err = errors.New("read the value from secrets, and join workloads")`, ""},
		{`const t = "secrets"; func f() { g("SELECT 1 FROM " + t) }`, usesSecrets},
		{`func f() { g("x" + h("SELECT 1 FROM secrets")) }`, usesSecrets},
		{`const t = "work" + "loads"; func f() { g("SELECT 1 FROM " + t + " WHERE a") }`, ""},
		{`func f(t string) { g("SELECT 1 FROM " + t) }`, builds},
		{`func f(t string) { g("TRUNCATE workloads, " + t) }`, builds},
		{`func f(t string) { g("INSERT INTO \"" + t + "\" VALUES (1)") }`, builds},
		{`func f(t string) { g(fmt.Sprintf("SELECT 1 FROM %s", t)) }`, builds},
		{`func f(t string) { g(fmt.Errorf("read it from %s", t), "from " + t) }`, ""},
		{`func f(s string) { g("SELECT 1 FROM workloads FOR UPDATE" + s) }`, ""},
		{`func f(s string) { g("a IS NOT DISTINCT FROM " + s, "DO UPDATE " + s) }`, ""},
	} {
		onePlanted(t, map[string]string{ownRepo: "package store\n" + test.code}, test.want)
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

	// A file with SQL that isn't a migration has the same rule.
	onePlanted(t, map[string]string{ownStore + "a.sql": "select 1 from secrets"}, usesSecrets)
	onePlanted(t, map[string]string{ownStore + "a.sql": "select 1 from workloads"}, "")

	// A renamed table stays its module's.
	renamed := map[string]string{nextSQLite: "ALTER TABLE workloads RENAME TO jobs;", nextTwin: ""}
	renamed[ownRepo] = "package store\nconst q = \"SELECT 1 FROM jobs\""
	onePlanted(t, renamed, "")

	renamed[secretsDir+"x.go"] = "package secrets\nconst q = \"SELECT 1 FROM jobs\""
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
			repository[name] = goFile(text)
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
