// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

func TestPagePlace(t *testing.T) {
	t.Parallel()

	var page kb.Page

	page.Fields = map[string]kb.Span{
		"tags":         {Start: 1, End: 9},
		"tags[1]":      {Start: 4, End: 8},
		"owner":        {Start: 10, End: 30},
		"owner.name":   {Start: 17, End: 30},
		"links[0].url": {Start: 40, End: 50},
	}

	for _, row := range []struct {
		key  string
		want kb.Span
	}{
		{"owner.name", page.Fields["owner.name"]},
		{"owner.mail", page.Fields["owner"]},
		{"owner.name.first", page.Fields["owner.name"]},
		{"tags[1]", page.Fields["tags[1]"]},
		{"tags[2]", page.Fields["tags"]},
		{"tags[1].label", page.Fields["tags[1]"]},
		{"title", kb.Span{Start: 0, End: 0}},
		{"links[1].url", kb.Span{Start: 0, End: 0}},
	} {
		if got := page.Place(row.key); got != row.want {
			t.Errorf("place %q: got %v, want %v", row.key, got, row.want)
		}
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestCorpus(t *testing.T) {
	t.Parallel()

	const (
		identifier = "one"
		statusKey  = "x-afakt-guide-status"
	)

	first := &kb.Page{
		Path: "a.md",
		Kind: kb.Kind{StatusKey: statusKey},
		Data: map[string]any{
			"x-afakt-id": identifier,
			"type":       "Guide",
			statusKey:    kb.WIP,
		},
	}
	second := &kb.Page{
		Path: "b.md",
		Data: map[string]any{"x-afakt-id": identifier, "type": 3, "status": kb.WIP},
	}
	corpus := kb.Corpus{Pages: []*kb.Page{first, second}}

	if first.ID() != identifier || first.Type() != "Guide" || first.Status() != kb.WIP {
		t.Error("metadata was not read")
	}

	if second.Type() != "" || second.Status() != "" {
		t.Error("missing or non-string metadata was not empty")
	}

	if corpus.At(second.Path) != second || corpus.At("missing.md") != nil {
		t.Error("path lookup failed")
	}

	if !slices.Equal(corpus.WithID(identifier), corpus.Pages) ||
		len(corpus.WithID("missing")) != 0 {
		t.Error("ID lookup failed")
	}
}

func TestIsRecord(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		name string
		want bool
	}{
		{"docs/src/constraints/one.yaml", true},
		{"docs/src/needs/one.yaml", true},
		{"docs/src/requirements/team/deep/one.yaml", true},
		{"docs/src/rules/engineering/one.yaml", true},
		{"docs/src/systems/_one.yaml", true},
		{"docs/src/requirements-extra/one.yaml", false},
		{"docs/src/records/config.yaml", false},
		{"docs/src/systems/one.yml", false},
		{"docs/src/systems.yaml", false},
		{"docs/src/systems/../records/config.yaml", false},
		{"other/docs/src/systems/one.yaml", false},
	} {
		if kb.IsRecord(row.name) != row.want {
			t.Errorf("record %q: want %v", row.name, row.want)
		}
	}
}
