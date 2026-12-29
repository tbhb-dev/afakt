// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers_test

import (
	"errors"
	"io"
	"maps"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

const network = "network"

// labeled is a table whose one worker has one label of people.
func labeled() *table {
	rows := oneWorker()
	rows.row.UserLabels = map[string]string{network: "home"}

	return rows
}

func set(key, value string) []worker.LabelChange {
	return []worker.LabelChange{{Op: worker.LabelAdd, Key: key, Value: value}}
}

// labelCase is a change of the one label of a worker, and what it has to do.
type labelCase struct {
	name, ref, id string
	revision      uint64
	changes       []worker.LabelChange
	change        func(*table)
	want          error
	writes        int
}

func labelCases() []labelCase {
	return []labelCase{
		{"a new label", studio, "a", 1, set("room", ""), nil, nil, 1},
		{"the same value", "a", "a", 1, set(network, "home"), nil, nil, 0},
		{"unknown", "attic", "a", 1, set("room", ""), nil, worker.ErrNotFound, 0},
		{"another ID under the name", studio, "b", 1, set("room", ""), nil, worker.ErrStale, 0},
		{"an old revision", studio, "a", 2, set("room", ""), nil, worker.ErrStale, 0},
		{
			"an old revision, the same value",
			"a",
			"a",
			2,
			set(network, "home"),
			nil,
			worker.ErrStale,
			0,
		},
		{"a part fails", "a", "a", 1, []worker.LabelChange{
			{Op: worker.LabelAdd, Key: "room", Value: "study"},
			{Op: worker.LabelRemove, Key: "floor", Value: ""},
		}, nil, worker.ErrNoLabel, 0},
		{removedMeanwhile, "a", "a", 1, set("room", ""), func(rows *table) {
			rows.between = func() { rows.gone = true }
		}, worker.ErrNotFound, 0},
		{"changed since the read", "a", "a", 1, set("room", ""), func(rows *table) {
			rows.between = func() { rows.row.Revision = 2 }
		}, worker.ErrStale, 0},
		{"the database fails", "a", "a", 1, set("room", ""), func(rows *table) {
			rows.fails = io.ErrClosedPipe
		}, io.ErrClosedPipe, 0},
	}
}

// Safety: a change writes only to the worker with this ID at this revision, applies
// whole or not at all, and keeps the revision if the labels stay as they were.
func TestLabel(t *testing.T) {
	t.Parallel()

	for _, test := range labelCases() {
		rows := labeled()
		if test.change != nil {
			test.change(rows)
		}

		directory := workers.NewDirectory(rows, "dev", nil)
		got, err := directory.Label(t.Context(), test.ref, test.id, test.revision, test.changes)

		if !errors.Is(err, test.want) || rows.writes != test.writes {
			t.Errorf("%s: %v after %d writes", test.name, err, rows.writes)
		}

		if test.writes == 0 && !maps.Equal(rows.row.UserLabels, labeled().row.UserLabels) {
			t.Errorf("%s: wrote %v", test.name, rows.row.UserLabels)
		}

		if err == nil {
			checkAnswer(t, got, rows)
		}
	}
}

// checkAnswer fails the test unless the answer is the worker as it is now, at the
// revision that a next change needs.
func checkAnswer(t *testing.T, got workers.Worker, rows *table) {
	t.Helper()

	if got.Revision != rows.row.Revision || !maps.Equal(got.UserLabels, rows.row.UserLabels) ||
		got.Ready.Status == "" {
		t.Errorf("answered %+v", got)
	}
}

// Safety: cordon and uncordon write only to the worker with this ID at this revision,
// keep the revision if the worker is in that state, and leave its readiness alone.
func TestCordon(t *testing.T) {
	t.Parallel()

	rows := labeled()
	rows.row.Version, rows.row.ReportedAt = "dev", time.Now()
	directory := workers.NewDirectory(rows, "dev", nil)

	for _, step := range []struct {
		cordon          bool
		revision, after uint64
		want            error
	}{
		{false, 1, 1, nil}, // It's open already.
		{true, 1, 2, nil},
		{true, 2, 2, nil}, // Twice.
		{false, 1, 2, worker.ErrStale},
		{false, 2, 3, nil},
		{false, 3, 3, nil},
	} {
		got, err := directory.Cordon(t.Context(), studio, "a", step.revision, step.cordon)
		if !errors.Is(err, step.want) || rows.row.Revision != step.after ||
			err == nil && (got.Unschedulable != step.cordon || got.Revision != step.after ||
				got.Ready.Status != worker.ReadyTrue) {
			t.Errorf("cordon %t at %d: %v, %+v", step.cordon, step.revision, err, got)
		}
	}

	rows.between = func() { rows.gone = true }

	_, err := directory.Cordon(t.Context(), "a", "a", 3, true)
	if !errors.Is(err, worker.ErrNotFound) || rows.row.Revision != 3 {
		t.Errorf("removed since the read: %v", err)
	}
}
