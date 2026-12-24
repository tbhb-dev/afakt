// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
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
			{ID: "", Path: source, Type: "Fruit", Title: "Pear", Description: ""},
		},
		Read: 2, Unreadable: []string{bad}, Unmatched: nil,
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}

	_, err = kb.Query(t.Context(), dir, "absent", []string{"typ:Fruit"})
	if _, ok := errors.AsType[*kbquery.UsageError](err); !ok {
		t.Errorf("unknown filter before an absent root: got %v", err)
	}

	_, err = kb.Query(t.Context(), dir, "absent", nil)
	if err == nil {
		t.Error("accepted an absent root")
	}

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = kb.Query(cancelled, dir, "..", nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled query: got %v", err)
	}
}
