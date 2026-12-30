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
)

var (
	// migrationFile is a file of goose, and whose it is.
	migrationFile = regexp.MustCompile(`^(?:internal/modules/([^/]+)/internal/store|` +
		`internal/platform(?:/.+)?)/migrate/(?:sqlite|postgresql)/[^/]+\.sql$`)
	migrationName = regexp.MustCompile(`^(\d{14})(?:_[a-z0-9]+)+\.sql$`)
	sqlComment    = regexp.MustCompile(`--[^\n]*|/\*(?s:.*?)\*/`)
	createdTable  = regexp.MustCompile(`(?i)\b(?:CREATE(?:\s+(?:TEMP|TEMPORARY|UNLOGGED|` +
		`VIRTUAL))?\s+TABLE(?:\s+IF\s+NOT\s+EXISTS)?|ALTER\s+TABLE(?:\s+IF\s+EXISTS)?` +
		`(?:\s+ONLY)?\s+` + sqlName + `\s+RENAME\s+TO)\s+(` + sqlName + `)`)
	// usedTables is each place where SQL expects a table, or a list of them.
	usedTables = regexp.MustCompile(`(?i)\b(?:FROM|JOIN|INTO|UPDATE|TABLE|REFERENCES|TRUNCATE|` +
		`CREATE\s[^;]*?\b(?:INDEX|TRIGGER)\b[^;]*?\bON)\s+(?:(?:IF\s+(?:NOT\s+)?EXISTS|ONLY|` +
		`TABLE|OR\s+(?:ROLLBACK|ABORT|REPLACE|FAIL|IGNORE))\s+)*(` + sqlName +
		`(?:(?:\s+(?:AS\s+)?\w+)?\s*,\s*` + sqlName + `)*)`)
	// builtName is a name that isn't written out. Only capitals count here, because
	// error messages say "from %s".
	builtName = regexp.MustCompile(`\b(?:FROM|JOIN|INTO|UPDATE|TABLE|REFERENCES)\s+` +
		`(?:(?:IF\s+(?:NOT\s+)?EXISTS|ONLY)\s+)*(?:\w+\.)?["\x60\[]?[\x00%]`)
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
func (all *tables) use(file string, line int, owner, text string) {
	text = noTable.ReplaceAllString(text, " ")

	for _, found := range usedTables.FindAllStringSubmatchIndex(text, -1) {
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
	var migrations []string

	sources, sql := map[string][]string{}, false

	err := fs.WalkDir(repository, "internal", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && skipped.MatchString(name):
			return fs.SkipDir
		case migrationFile.MatchString(name):
			migrations = append(migrations, name)
		case path.Ext(name) == ".go" && strings.HasPrefix(name, "internal/modules/"):
			sources[path.Dir(name)] = append(sources[path.Dir(name)], name)
		}

		sql = sql || path.Ext(name) == ".sql"

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk: %w", err)
	}

	// A test that reads nothing would pass.
	if !sql {
		return nil, errMissing
	}

	all := &tables{owners: map[string]string{}, problems: nil}

	err = all.migrations(repository, migrations)
	if err != nil {
		return nil, err
	}

	for _, names := range sources {
		err = all.packageFiles(repository, names)
		if err != nil {
			return nil, err
		}
	}

	slices.Sort(all.problems)

	return slices.Compact(all.problems), nil
}

// migrations learns who has which table, and then checks each file.
func (all *tables) migrations(repository fs.FS, names []string) error {
	texts, times := map[string]string{}, map[string]string{}

	for _, name := range names {
		data, err := fs.ReadFile(repository, name)
		if err != nil {
			return err //nolint:wrapcheck // It names the file.
		}

		// The comments go, and their lines stay.
		texts[name] = sqlComment.ReplaceAllStringFunc(string(data), func(comment string) string {
			return " " + strings.Repeat("\n", strings.Count(comment, "\n"))
		})

		all.create(name, texts[name])
		all.checkName(repository, name, times)
	}

	for _, name := range names {
		all.use(name, 1, ownerOf(name), texts[name])
	}

	return nil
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

// packageFiles checks the Go files of one folder of a module.
func (all *tables) packageFiles(repository fs.FS, names []string) error {
	files, constants := []source{}, map[string]ast.Expr{}

	for _, name := range names {
		file, err := parse(repository, name)
		if err != nil {
			return err
		}

		files = append(files, file)

		ast.Inspect(file.code, func(node ast.Node) bool {
			if declared, ok := node.(*ast.GenDecl); ok && declared.Tok == token.CONST {
				for _, spec := range declared.Specs {
					if value, ok := spec.(*ast.ValueSpec); ok {
						for i := range min(len(value.Names), len(value.Values)) {
							constants[value.Names[i].Name] = value.Values[i]
						}
					}
				}
			}

			return true
		})
	}

	for _, file := range files {
		module := strings.Split(file.name, "/")[2]

		inStrings(file.code, constants, func(at token.Pos, text string) {
			line := file.lines.Position(at).Line
			text = sqlComment.ReplaceAllString(text, " ")

			if builtName.MatchString(noTable.ReplaceAllString(text, " ")) {
				all.refuse(file.name, line, "puts a table's name together, against M30. SQL takes "+
					"it only from a constant")
			}

			all.use(file.name, line, module, text)
		})
	}

	return nil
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
		if text, err := strconv.Unquote(node.Value); err == nil && node.Kind == token.STRING {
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

// Each planted case adds its files to three tables of three owners, and has the one
// problem, or none.
func TestPlantedTables(t *testing.T) {
	t.Parallel()

	const (
		mine   = "internal/modules/workloads/internal/store/"
		theirs = "internal/modules/secrets/internal/store/migrate/"
		lite   = mine + "migrate/sqlite/20261230120000_a.sql"
		pg     = mine + "migrate/postgresql/20261230120000_a.sql"
		events = "internal/platform/events/migrate/"
		repo   = mine + "workload_repo.go"
		built  = "puts a table's name together"
		secret = "uses the table secrets, against M30"
	)

	base := map[string]string{
		theirs + "sqlite/20261230100000_s.sql":     "CREATE TABLE secrets (id TEXT);",
		theirs + "postgresql/20261230100000_s.sql": "CREATE TABLE secrets (id TEXT);",
		events + "sqlite/20261230110000_o.sql":     "CREATE TABLE outbox_messages (id TEXT);",
		events + "postgresql/20261230110000_o.sql": "CREATE TABLE IF NOT EXISTS outbox_messages ();",
		lite: "-- +goose Up\nCREATE TABLE workloads (id TEXT);",
		pg:   "CREATE TABLE public.\"workloads\" (id TEXT);",
	}

	// Each is a Go file of workloads, after its package clause.
	for _, test := range []struct{ code, want string }{
		{`const q = "SELECT * FROM workloads w JOIN workloads o ON 1"`, ""},
		{`const q = "SELECT * FROM workloads w JOIN secrets s ON 1"`, secret},
		{`const q = "SELECT * FROM " + "workloads, " + "secrets"`, secret},
		{"const q = `select * from workloads as w, \"secrets\"`", secret},
		{"const q = `DELETE FROM -- c\n secrets`", secret},
		{`const q = "UPDATE OR IGNORE secrets SET a = 1"`, secret},
		{`const q = "INSERT INTO outbox_messages (id) VALUES (?)"`, "of internal/platform"},
		{`var err = errors.New("read it from the disk, not from a table of secrets")`, ""},
		{`const t = "secrets"; func f() { g("SELECT 1 FROM " + t) }`, secret},
		{`func f() { g("x" + h("SELECT 1 FROM secrets")) }`, secret},
		{`const t = "work" + "loads"; func f() { g("SELECT 1 FROM " + t + " WHERE a") }`, ""},
		{`func f(t string) { g("SELECT 1 FROM " + t) }`, built},
		{`func f(t string) { g("INSERT INTO \"" + t + "\" VALUES (1)") }`, built},
		{`func f(t string) { g(fmt.Sprintf("SELECT 1 FROM %s", t)) }`, built},
		{`func f(t string) { g(fmt.Errorf("read it from %s", t), "from " + t) }`, ""},
		{`func f(s string) { g("SELECT 1 FROM workloads FOR UPDATE" + s) }`, ""},
		{`func f(s string) { g("a IS NOT DISTINCT FROM " + s, "DO UPDATE " + s) }`, ""},
	} {
		onePlanted(t, base, map[string]string{repo: "package store\n" + test.code}, test.want)
	}

	const next = mine + "migrate/sqlite/20261230130000_b.sql"

	twin := strings.Replace(next, "sqlite", "postgresql", 1)

	// Each is a migration of workloads in SQLite, with an empty one for PostgreSQL.
	for _, test := range []struct{ sql, want string }{
		{"CREATE TABLE a (w TEXT REFERENCES workloads (id));", ""},
		{"CREATE TABLE a (s TEXT REFERENCES secrets (id));", "uses the table secrets, against M53"},
		{"CREATE INDEX a ON workloads (id); /* FROM secrets */", ""},
		{"CREATE UNIQUE INDEX a ON secrets (id);", secret},
		{"CREATE TRIGGER a BEFORE UPDATE ON secrets BEGIN SELECT 1; END;", secret},
		{"CREATE TABLE secrets (id TEXT);", "creates the table secrets, which secrets creates too"},
		{"ALTER TABLE workloads RENAME TO secrets;", "which secrets creates too"},
	} {
		onePlanted(t, base, map[string]string{next: test.sql, twin: ""}, test.want)
	}

	// A renamed table stays its module's.
	renamed := map[string]string{next: "ALTER TABLE workloads RENAME TO jobs;", twin: ""}
	other := "internal/modules/secrets/x.go"

	renamed[repo] = "package store\nconst q = \"SELECT 1 FROM jobs\""
	onePlanted(t, base, renamed, "")
	renamed[other] = "package secrets\nconst q = \"SELECT 1 FROM jobs\""
	onePlanted(t, base, renamed, "of the module workloads")

	for _, test := range []struct{ file, want string }{
		{"20261230130000_add_b2.sql", ""},
		{"0001_b.sql", "isn't named"},
		{"20261232130000_b.sql", "isn't named"},
		{"20261230130000_AddB.sql", "isn't named"},
		{"20261230100000_b.sql", "has the time of " + theirs},
		{"20261230120000_b.sql", "has the time of " + mine},
	} {
		onePlanted(t, base, map[string]string{
			mine + "migrate/sqlite/" + test.file: "", mine + "migrate/postgresql/" + test.file: "",
		}, test.want)
	}

	onePlanted(t, base, map[string]string{next: ""}, "has no file of its name in postgresql")
	onePlanted(t, base, map[string]string{twin: ""}, "has no file of its name in sqlite")
}

// onePlanted wants no problem from the files, or one that says want.
func onePlanted(t *testing.T, base, files map[string]string, want string) {
	t.Helper()

	repository := fstest.MapFS{}

	for _, planted := range []map[string]string{base, files} {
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
