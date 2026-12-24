// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/kb"
	model "go.tbhb.dev/afakt/internal/domain/kb"
)

const (
	schema       = "docs/cue/schema.cue"
	checkoutCUE  = "rules/docs/schemas/docs.cue"
	checkoutJSON = "rules/docs/schemas/frontmatter.schema.json"
	treeCUE      = "docs/cue/shared.cue"
	treeJSON     = "docs/frontmatter.schema.json"
	broken       = "package docs\nbad {"
	guide        = "---\ntype: Guide\nstatus: old\nx-afakt-staged-status: staged\nx-afakt-disk-status: disk\n---\n"
)

// statusIn writes a schema in which key holds the status of a page.
func statusIn(t *testing.T, root, key string) {
	t.Helper()

	data, err := schemas.ReadFile("testdata/schemas/" + schema)
	if err != nil {
		t.Fatal(err)
	}

	write(t, root, schema, strings.Replace(string(data), "status?:", key+"?:", 1))
}

func commit(t *testing.T, root string) {
	t.Helper()
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
}

func checkStatus(t *testing.T, corpus *model.Corpus, want string) {
	t.Helper()

	if corpus == nil {
		t.Fatal("missing view")

		return
	}

	if got := requirePage(t, corpus, source).Status(); got != want {
		t.Errorf("status %q, want %q", got, want)
	}
}

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestEachViewUsesItsSchemas(t *testing.T) {
	root := repository(t)
	writeSchemas(t, root)
	write(t, root, source, guide)
	commit(t, root)
	statusIn(t, root, `"x-afakt-staged-status"`)
	git(t, root, "add", ".")
	statusIn(t, root, `"x-afakt-disk-status"`)

	for staged, want := range map[bool]string{false: "disk", true: "staged"} {
		_, now, before, err := kb.Load(t.Context(), root, "", "HEAD", staged, nil)
		if err != nil {
			t.Fatal(err)
		}

		checkStatus(t, now, want)
		checkStatus(t, before, "old")
	}
}

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestUnusableBaseSchemas(t *testing.T) {
	for name, row := range map[string]struct{ prepare, repair func(root string) }{
		"absent": {func(string) {}, func(root string) { writeSchemas(t, root) }},
		"broken": {
			func(root string) {
				writeSchemas(t, root)
				write(t, root, schema, broken)
			},
			func(root string) { statusIn(t, root, "status") },
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := repository(t)
			write(t, root, source, guide)
			row.prepare(root)
			commit(t, root)

			_, _, _, err := kb.Load(t.Context(), root, "", "HEAD", false, nil)
			if err == nil {
				t.Fatal("accepted these schemas on disk")
			}

			row.repair(root)

			_, now, before, err := kb.Load(t.Context(), root, "", "HEAD", false, nil)
			if err != nil {
				t.Fatal(err)
			}

			checkStatus(t, now, "old")
			checkStatus(t, before, "")
		})
	}
}

func move(t *testing.T, root, from, target string) {
	t.Helper()

	err := os.Rename(filepath.Join(root, from), filepath.Join(root, target))
	if err != nil {
		t.Fatal(err)
	}
}

func TestSchemaPlaces(t *testing.T) {
	t.Parallel()

	for name, arrange := range map[string]func(root string){
		"checkout": func(root string) {
			write(t, root, "docs/cue/nested/ignored.cue", broken)
			write(t, root, "docs/cue/README.md", broken)
		},
		"test tree": func(root string) {
			move(t, root, checkoutCUE, treeCUE)
			move(t, root, checkoutJSON, treeJSON)
		},
	} {
		root := t.TempDir()
		writeSchemas(t, root)
		write(t, root, source, guide)
		arrange(root)

		_, now, _, err := kb.Load(t.Context(), root, root, "", false, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		checkStatus(t, now, "old")
	}
}

func TestUnusableSchemas(t *testing.T) {
	t.Parallel()

	for name, row := range map[string]struct {
		arrange func(root string)
		want    string // A part of the error.
	}{
		"one missing": {
			func(root string) { move(t, root, checkoutJSON, "elsewhere.json") },
			`"` + checkoutJSON + `"] or ["` + treeCUE + `" "` + treeJSON + `"], and found ["` + checkoutCUE + `"]`,
		},
		"mixed places": {
			func(root string) { move(t, root, checkoutCUE, treeCUE) },
			`found ["` + checkoutJSON + `" "` + treeCUE + `"]`,
		},
		"both places": {
			func(root string) {
				write(t, root, treeCUE, "package docs\n")
				write(t, root, treeJSON, "{}")
			},
			`found ["` + strings.Join([]string{checkoutCUE, checkoutJSON, treeCUE, treeJSON}, `" "`) + `"]`,
		},
		"invalid CUE": {func(root string) { write(t, root, schema, broken) }, "parse " + schema},
	} {
		root := t.TempDir()
		writeSchemas(t, root)
		write(t, root, source, guide)
		row.arrange(root)

		_, now, _, err := kb.Load(t.Context(), root, root, "", false, nil)
		if now != nil || err == nil || !strings.Contains(err.Error(), row.want) {
			t.Errorf("%s: got %v, want %s", name, err, row.want)
		}
	}
}

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestNothingToCheckNeedsNoSchemas(t *testing.T) {
	root := repository(t)

	report, _, _, err := kb.Load(t.Context(), root, "", "", false, nil)
	if err != nil || report.Pages != 0 {
		t.Fatalf("%d pages, %v", report.Pages, err)
	}
}
