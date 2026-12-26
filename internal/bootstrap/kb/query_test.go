// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/kb"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

func TestQuery(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", t.TempDir()) // Without Git.

	writeSchemas(t, root)
	write(t, root, source, "---\ntype: Fruit\ntitle: Pear\ntags: [green]\n---\n")
	write(t, root, record, "type: Fruit\n")
	write(t, root, bad, "invalid")

	dir := filepath.Join(root, "docs")

	got, err := kb.Query(t.Context(), dir, "..", []string{"type:Fruit", "tag:green"})
	want := kbquery.Answer{
		Results: []kbquery.Result{
			{
				ID:          "",
				Path:        source,
				Type:        "Fruit",
				Status:      "",
				Title:       "Pear",
				Description: "",
				Lines:       nil,
			},
		},
		Read: 2, Unreadable: []string{bad}, Unmatched: nil,
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}

	// A tree without pages fails to load, so a usage error comes before that.
	const absent = "absent"

	empty := t.TempDir()

	for _, row := range []struct {
		tree, filter string
		usage        bool
	}{
		{absent, "Fruit", true},
		{absent, "folder:" + empty, false},
		{absent, "", false},
		{empty, "folder:" + root, true},
		{empty, "typ:Fruit", false},
		{"..", "typ:Fruit", true},
		{"..", "folder:" + empty, true},
		{empty, "folder:" + filepath.Join(empty, "typo"), true},
		{"..", "folder:" + filepath.Join(root, bad), true},
		{"..", "made-of:src", true},
	} {
		_, err = kb.Query(t.Context(), dir, row.tree, strings.Fields(row.filter))
		if _, usage := errors.AsType[*kbquery.UsageError](err); err == nil || usage != row.usage {
			t.Errorf("%s in %s: got %v", row.filter, row.tree, err)
		}
	}

	// Paths start at the current folder.
	for _, folder := range []string{"src", filepath.Join(root, "docs"), ".."} {
		got, err = kb.Query(t.Context(), dir, "..", []string{"folder:" + folder})
		if err != nil || len(got.Results) != 2 {
			t.Errorf("folder %s: got %+v, %v", folder, got, err)
		}
	}

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = kb.Query(cancelled, dir, "..", nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled query: got %v", err)
	}
}

// No file uses the relation, and the folder has only schemas.
func TestQueryWithoutResults(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeSchemas(t, root)
	write(t, root, record, "type: Fruit\n")

	for _, filter := range []string{"made-of:" + record, "folder:docs/cue"} {
		got, err := kb.Query(t.Context(), root, root, []string{filter})
		if err != nil || !slices.Equal(got.Unmatched, []string{filter}) {
			t.Errorf("%s: got %+v, %v", filter, got, err)
		}
	}
}

func TestQueryTexts(t *testing.T) {
	t.Parallel()

	const texts = "docs/src/records/texts.json"

	root := t.TempDir()
	writeSchemas(t, root)
	write(t, root, record, "type: Fruit\ntaste: {is: sweet}\n")

	checkTitle := func(want string) {
		t.Helper()

		answer, err := kb.Query(t.Context(), root, root, nil)
		if err != nil || len(answer.Results) != 1 || answer.Results[0].Title != want {
			t.Errorf("got %+v, %v; want title %q", answer, err, want)
		}
	}

	checkTitle(record)
	write(t, root, texts,
		`{"Fruit": [{"key": "taste.is", "before": "it's ", "after": "."}]}`)
	checkTitle("It's sweet.")

	write(t, root, texts, `{"Fruit": `)

	_, err := kb.Query(t.Context(), root, root, nil)
	if err == nil || !strings.Contains(err.Error(), texts) {
		t.Errorf("invalid JSON: got %v", err)
	}
}
