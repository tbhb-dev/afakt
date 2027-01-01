// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const fixedNameRecipe = `set -o pipefail
make-data | afakt workload exec -i --local "$id" -- sh -c 'cat > /workspace/data.new' &&
  afakt workload exec --local "$id" -- mv /workspace/data.new /workspace/data
`

// Run the second upload after the first has finished writing and before it publishes.
const recipeAfakt = `#!/bin/bash
while [ "$#" -gt 0 ] && [ "$1" != -- ]; do shift; done
[ "$#" -ge 2 ] || exit 2
shift
if [ "$1" = mv ] && [ -n "$SECOND" ]; then
  SECOND= CUT=1 bash -c "$RECIPE"
  [ "$?" -eq 1 ] || exit 99
fi
if [ "$1" = mktemp ]; then
  file=$("${@//\/workspace/$FOLDER}") && echo "/workspace/${file##*/}"
  exit
fi
exec "${@//\/workspace/$FOLDER}"
`

const recipeMakeData = `#!/bin/bash
printf part
[ -z "$CUT" ] && printf ' and rest'
`

func replaceFileRecipe(t *testing.T) string {
	t.Helper()

	const pages = "../../../../docs/src/content/docs/manual/reference/commands/afakt/"

	page, err := os.ReadFile(pages + "afakt-workload-exec.1.md")
	if err != nil {
		t.Fatal(err)
	}

	_, section, _ := strings.Cut(string(page), "\n### Replace a file\n")
	section, _, _ = strings.Cut("\n"+section, "\n##")

	_, block, _ := strings.Cut(section, "\n```sh\n")

	end := strings.Index(block, "\n```\n")
	if end < 0 {
		t.Fatal("missing sh block under Replace a file")
	}

	return block[:end+1]
}

func recipeCommands(t *testing.T) string {
	t.Helper()

	bin := t.TempDir()
	for name, script := range map[string]string{"afakt": recipeAfakt, "make-data": recipeMakeData} {
		//nolint:gosec // The stand-ins must be executable and are private to this test.
		err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	return bin
}

func TestReplaceFileRecipe(t *testing.T) {
	t.Parallel()

	recipe := replaceFileRecipe(t)
	bin := recipeCommands(t)

	const complete = "part and rest"
	for _, test := range []struct {
		name, recipe, cut, second, want string
		status                          int
	}{
		{name: "complete", recipe: recipe, cut: "", second: "", want: complete, status: 0},
		{name: "cut", recipe: recipe, cut: "1", second: "", want: "old", status: 1},
		{name: "second_cut", recipe: recipe, cut: "", second: "1", want: complete, status: 0},
		{name: "fixed_name_control", recipe: fixedNameRecipe, cut: "", second: "1", want: "part", status: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			folder := t.TempDir()
			destination := filepath.Join(folder, "data")

			err := os.WriteFile(destination, []byte("old"), 0o600)
			if err != nil {
				t.Fatal(err)
			}

			//nolint:gosec // Bash runs the checked-in recipe or the control above.
			cmd := exec.CommandContext(t.Context(), "/bin/bash", "-c", test.recipe)
			cmd.Env = append(cmd.Environ(),
				"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
				"BASH_ENV=", "FOLDER="+folder, "RECIPE="+test.recipe,
				"id=test", "CUT="+test.cut, "SECOND="+test.second,
			)

			output, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != test.status {
				t.Fatalf("want exit %d, got %v\n%s", test.status, err, output)
			}

			//nolint:gosec // The destination is in t.TempDir().
			got, err := os.ReadFile(destination)
			if err != nil {
				t.Fatal(err)
			}

			if string(got) != test.want {
				t.Errorf("destination contains %q, want %q", got, test.want)
			}
		})
	}
}
