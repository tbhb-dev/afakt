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
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

var migrationName = regexp.MustCompile(`^([0-9]{4})_[a-z0-9_]+\.up\.sql$`)

// migrationDatabases are the folders of a set, one for each database.
func migrationDatabases() []string { return []string{"postgresql", "sqlite"} }

// migrationFiles returns the files of each number, as paths, and those that
// aren't named or placed as a migration is.
func migrationFiles(repository fs.FS) (map[int][]string, []string, error) {
	files, problems := map[int][]string{}, []string{}

	for _, tree := range []string{"internal/platform", "internal/modules"} {
		names, err := sqlFiles(repository, tree)
		if err != nil {
			return nil, nil, err
		}

		for _, name := range names {
			parts := migrationName.FindStringSubmatch(path.Base(name))
			if parts == nil || !slices.Contains(migrationDatabases(), path.Base(path.Dir(name))) {
				problems = append(problems, name+" isn't sqlite/ or postgresql/NNNN_name.up.sql")

				continue
			}

			number, _ := strconv.Atoi(parts[1]) // Four digits always convert.
			files[number] = append(files[number], name)
		}
	}

	return files, problems, nil
}

// sqlFiles lists the SQL files of a tree, apart from test data.
func sqlFiles(repository fs.FS, tree string) ([]string, error) {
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

// migrationProblems says what breaks M31: each number is one migration of one
// set, with a file for each database, and none is missing.
func migrationProblems(repository fs.FS) ([]string, error) {
	files, problems, err := migrationFiles(repository)
	if err != nil {
		return nil, err
	}

	// A test that reads nothing would pass.
	if len(files) == 0 {
		return append(problems, "no migration at all"), nil
	}

	numbers := slices.Sorted(maps.Keys(files))
	for index, number := range numbers {
		want := 1
		if index > 0 {
			want = numbers[index-1] + 1
		}

		if number != want {
			problems = append(problems, fmt.Sprintf("number %04d is missing", want))
		}

		// One migration has one name in one set, once for each database.
		var found, migrations []string

		for _, name := range files[number] {
			database := path.Base(path.Dir(name))
			found = append(found, database)
			migrations = append(migrations, path.Join(path.Dir(path.Dir(name)), path.Base(name)))
		}

		slices.SortFunc(found, cmp.Compare)

		if len(slices.Compact(migrations)) != 1 || !slices.Equal(found, migrationDatabases()) {
			problems = append(problems, fmt.Sprintf("number %04d needs one file in each of %s "+
				"of one set, and has %s", number, strings.Join(migrationDatabases(), " and "),
				strings.Join(files[number], ", ")))
		}
	}

	return problems, nil
}

func TestMigrationNumbers(t *testing.T) {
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
func TestMigrationNumberRules(t *testing.T) {
	t.Parallel()

	const (
		repeated = "number 0001 needs"
		first    = "internal/platform/database/migrate/"
		second   = "internal/modules/m/internal/store/migrate/"
		one      = "/0001_a.up.sql"
		two      = "/0002_b.up.sql"
	)

	both := func(set, file string) []string {
		return []string{set + "sqlite" + file, set + "postgresql" + file}
	}

	for name, test := range map[string]struct {
		files []string
		want  string
	}{
		"two sets":        {slices.Concat(both(first, one), both(second, two)), ""},
		"one set":         {slices.Concat(both(first, one), both(first, two)), ""},
		"a repeat":        {slices.Concat(both(first, one), both(second, one)), repeated},
		"a repeat in one": {slices.Concat(both(first, one), both(first, "/0001_c.up.sql")), repeated},
		"a gap":           {slices.Concat(both(first, one), both(second, "/0003_b.up.sql")), "0002 is missing"},
		"a late start":    {both(second, two), "number 0001 is missing"},
		"one database":    {[]string{first + "sqlite" + one}, repeated},
		"two names": {
			[]string{first + "sqlite" + one, first + "postgresql/0001_c.up.sql"}, repeated,
		},
		"two halves":     {[]string{first + "sqlite" + one, second + "postgresql" + one}, repeated},
		"a wrong folder": {append(both(first, one), first+"mysql"+two), "isn't sqlite/ or postgresql/"},
		"a wrong name":   {append(both(first, one), first+"sqlite/two.sql"), "isn't sqlite/ or"},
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
