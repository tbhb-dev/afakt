// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"maps"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// numbered returns this many labels.
func numbered(count int) map[string]string {
	labels := map[string]string{}
	for number := range count {
		labels["k"+strconv.Itoa(number)] = ""
	}

	return labels
}

// Safety: a worker never has more than 64 labels of people. Changes that end at the
// bound or below it go through, however many there are on the way.
func TestLabelBound(t *testing.T) {
	t.Parallel()

	more := workloads.LabelChange{Op: workloads.LabelAdd, Key: "more", Value: ""}
	less := workloads.LabelChange{Op: workloads.LabelRemove, Key: "k0", Value: ""}

	for _, test := range []struct {
		name    string
		before  int
		changes []workloads.LabelChange
		want    error
	}{
		{"just below", domain.MaxUserLabels - 2, []workloads.LabelChange{more}, nil},
		{"at the bound", domain.MaxUserLabels - 1, []workloads.LabelChange{more}, nil},
		{"just above", domain.MaxUserLabels, []workloads.LabelChange{more}, workloads.ErrTooManyLabels},
		{"one more, one less", domain.MaxUserLabels, []workloads.LabelChange{more, less}, nil},
	} {
		after, err := domain.ChangeLabels(numbered(test.before), test.changes)
		if !errors.Is(err, test.want) || (err == nil) != (after != nil) ||
			len(after) > domain.MaxUserLabels {
			t.Errorf("%s: %d labels, %v", test.name, len(after), err)
		}
	}
}

// Safety: every change applies or none does, and replace and remove need the label,
// which an empty value counts as. The caller's labels stay as they are.
func TestChangeLabels(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		key := rapid.SampledFrom([]string{"a", "b", "c", "os"})
		value := rapid.SampledFrom([]string{"", "x", "y", "bad value"})
		before := rapid.MapOfN(rapid.SampledFrom([]string{"a", "b"}), value, 0, 2).
			Draw(run, "before")
		changes := rapid.SliceOfN(rapid.Custom(func(draw *rapid.T) workloads.LabelChange {
			change := workloads.LabelChange{
				Op: rapid.SampledFrom([]string{
					workloads.LabelAdd, workloads.LabelReplace, workloads.LabelRemove,
				}).Draw(draw, "op"),
				Key: key.Draw(draw, "key"), Value: "",
			}
			if change.Op != workloads.LabelRemove {
				change.Value = value.Draw(draw, "value")
			}

			return change
		}), 1, 4).Draw(run, "changes")
		kept := maps.Clone(before)

		want, refused := modelChanges(before, changes)
		after, err := domain.ChangeLabels(before, changes)

		if !errors.Is(err, refused) || !maps.Equal(after, want) || !maps.Equal(before, kept) {
			run.Fatalf("got %v, %v from %v, want %v, %v", after, err, before, want, refused)
		}
	})
}

func TestChangeLabelsRejectsBatch(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		change workloads.LabelChange
		want   error
	}{
		{workloads.LabelChange{Op: workloads.LabelAdd, Key: "os", Value: "x"}, workloads.ErrInvalidLabel},
		{workloads.LabelChange{Op: workloads.LabelReplace, Key: "absent", Value: "x"}, workloads.ErrNoLabel},
	} {
		before := map[string]string{"existing": ""}
		changes := []workloads.LabelChange{
			{Op: workloads.LabelAdd, Key: "added", Value: "x"},
			test.change,
		}
		after, err := domain.ChangeLabels(before, changes)

		if after != nil || !errors.Is(err, test.want) {
			t.Errorf("%+v left %v and returned %v, want %v", test.change, after, err, test.want)
		}

		if !maps.Equal(before, map[string]string{"existing": ""}) {
			t.Errorf("changed caller's labels: %v", before)
		}
	}
}

// modelChanges is what ChangeLabels has to do with a few changes to a few labels.
func modelChanges(
	before map[string]string, changes []workloads.LabelChange,
) (map[string]string, error) {
	after := maps.Clone(before)

	for _, change := range changes {
		_, there := after[change.Key]

		switch {
		case change.Key == "os" || change.Value == "bad value":
			return nil, workloads.ErrInvalidLabel
		case change.Op == workloads.LabelAdd:
			after[change.Key] = change.Value
		case !there:
			return nil, workloads.ErrNoLabel
		case change.Op == workloads.LabelReplace:
			after[change.Key] = change.Value
		default:
			delete(after, change.Key)
		}
	}

	return after, nil
}
