// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Rule M31 of RFC 0018 (tbhb-dev/afakt#3008). It reads the files and imports no
// module, so a new module's migrations need no line here.

package layers_test

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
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
	postgresMigrationDir = "postgresql"
	sqliteMigrationDir   = "sqlite"
)

var migrationTimeName = regexp.MustCompile(`^([0-9]{14})_[a-z0-9_]+\.sql$`)

// migrationDatabases are the folders of a set, one for each database.
func migrationDatabases() []string { return []string{postgresMigrationDir, sqliteMigrationDir} }

// migrationFiles returns the files of each time, as paths, and those that aren't
// named or placed as a migration is.
func migrationFiles(repository fs.FS) (map[string][]string, []string, error) {
	files, problems := map[string][]string{}, []string{}

	for _, tree := range []string{"internal/platform", "internal/modules"} {
		names, err := migrationSQLFiles(repository, tree)
		if err != nil {
			return nil, nil, err
		}

		for _, name := range names {
			instant, named := migrationTime(path.Base(name))
			if !named || !slices.Contains(migrationDatabases(), path.Base(path.Dir(name))) {
				problems = append(problems,
					name+" isn't sqlite/ or postgresql/YYYYMMDDHHMMSS_name.sql, with a time in UTC")

				continue
			}

			files[instant] = append(files[instant], name)
		}
	}

	return files, problems, nil
}

// migrationTime returns the time in a migration's name, if it has one.
func migrationTime(name string) (string, bool) {
	parts := migrationTimeName.FindStringSubmatch(name)
	if parts == nil {
		return "", false
	}

	_, err := time.Parse("20060102150405", parts[1])

	return parts[1], err == nil
}

// migrationSQLFiles lists the SQL files of a tree, apart from test data.
func migrationSQLFiles(repository fs.FS, tree string) ([]string, error) {
	var names []string

	err := fs.WalkDir(repository, tree, func(name string, entry fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist) && name == tree:
			return nil // The tree has no code yet.
		case err != nil:
			return err
		case entry.IsDir() && entry.Name() == "testdata":
			return fs.SkipDir
		case !entry.IsDir() && path.Ext(name) == ".sql":
			names = append(names, name)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the SQL files of %s: %w", tree, err)
	}

	return names, nil
}

// migrationProblems says what breaks M31: each time is one migration of one set,
// with a file for each database. Gaps between times are normal.
func migrationProblems(repository fs.FS) ([]string, error) {
	files, problems, err := migrationFiles(repository)
	if err != nil {
		return nil, err
	}

	// A test that reads nothing would pass.
	if len(files) == 0 {
		return append(problems, "no migration at all"), nil
	}

	for _, instant := range slices.Sorted(maps.Keys(files)) {
		// One migration has one name in one set, once for each database.
		var found, migrations []string

		for _, name := range files[instant] {
			database := path.Base(path.Dir(name))
			found = append(found, database)
			migrations = append(migrations, path.Join(path.Dir(path.Dir(name)), path.Base(name)))
		}

		slices.SortFunc(found, cmp.Compare)

		if len(slices.Compact(migrations)) != 1 || !slices.Equal(found, migrationDatabases()) {
			problems = append(problems, fmt.Sprintf("time %s needs one file in each of %s "+
				"of one set, and has %s", instant, strings.Join(migrationDatabases(), " and "),
				strings.Join(files[instant], ", ")))
		}
	}

	return problems, nil
}

func TestMigrationTimes(t *testing.T) {
	t.Parallel()

	problems, err := migrationProblems(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}

	for _, problem := range problems {
		t.Errorf("%s, against M31. See RFC 0018 (tbhb-dev/afakt#3008), rules.md", problem)
	}
}

// Each planted tree breaks M31 in one way, or in none.
func TestMigrationTimeRules(t *testing.T) {
	t.Parallel()

	const (
		repeated = "time 20270101000001 needs"
		wrong    = "isn't sqlite/ or postgresql/"
		first    = "internal/platform/database/migrate/"
		second   = "internal/modules/m/internal/store/migrate/"
		one      = "/20270101000001_a.sql"
		two      = "/20270101000002_b.sql"
	)

	both := func(set, file string) []string {
		return []string{set + sqliteMigrationDir + file, set + postgresMigrationDir + file}
	}

	for name, test := range map[string]struct {
		files []string
		want  string
	}{
		"two sets":        {slices.Concat(both(first, one), both(second, two)), ""},
		"one set":         {slices.Concat(both(first, one), both(first, two)), ""},
		"gaps":            {slices.Concat(both(first, one), both(second, "/20280630120000_b.sql")), ""},
		"a repeat":        {slices.Concat(both(first, one), both(second, one)), repeated},
		"a repeat in one": {slices.Concat(both(first, one), both(first, "/20270101000001_c.sql")), repeated},
		"one database":    {[]string{first + sqliteMigrationDir + one}, repeated},
		"two names": {
			[]string{first + sqliteMigrationDir + one, first + postgresMigrationDir + "/20270101000001_c.sql"}, repeated,
		},
		"two halves":     {[]string{first + sqliteMigrationDir + one, second + postgresMigrationDir + one}, repeated},
		"a wrong folder": {append(both(first, one), first+"mysql"+two), wrong},
		"a wrong name":   {append(both(first, one), first+"sqlite/two.sql"), wrong},
		"a number":       {both(first, "/0001_a.up.sql"), wrong},
		"no such time":   {both(first, "/20271301000000_a.sql"), wrong},
		"none":           {[]string{"internal/platform/a.go"}, "no migration at all"},
	} {
		planted := fstest.MapFS{}
		for _, file := range test.files {
			planted[file] = goFile("")
		}

		problems, err := migrationProblems(planted)
		if err != nil {
			t.Fatal(err)
		}

		got := strings.Join(problems, "; ")
		if (test.want == "") != (got == "") || !strings.Contains(got, test.want) {
			t.Errorf("%s: got %q, want %q", name, got, test.want)
		}
	}
}
