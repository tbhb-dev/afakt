// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

const (
	network = "network"
	home    = "home"
	ownLast = "hypervisor"
)

// Safety: a person can't set or remove a label of the worker, and keys and values have
// their form.
func TestLabelChange(t *testing.T) {
	t.Parallel()

	long := "a" + strings.Repeat("b", 62)

	for _, test := range []struct {
		change worker.LabelChange
		valid  bool
	}{
		{worker.LabelChange{Op: worker.LabelAdd, Key: network, Value: home}, true},
		{worker.LabelChange{Op: worker.LabelReplace, Key: "a.b_c-1", Value: "A.b_c-1"}, true},
		{worker.LabelChange{Op: worker.LabelAdd, Key: long, Value: long}, true},
		{worker.LabelChange{Op: worker.LabelAdd, Key: network, Value: ""}, true},
		{worker.LabelChange{Op: worker.LabelRemove, Key: network, Value: ""}, true},
		{worker.LabelChange{Op: worker.LabelRemove, Key: network, Value: home}, false},
		{worker.LabelChange{Op: "test", Key: network, Value: home}, false},
		{worker.LabelChange{Op: worker.LabelAdd, Key: "os", Value: home}, false},
		{worker.LabelChange{Op: worker.LabelReplace, Key: "architecture", Value: "mips"}, false},
		{worker.LabelChange{Op: worker.LabelRemove, Key: ownLast, Value: ""}, false},
		{worker.LabelChange{Op: worker.LabelAdd, Key: "", Value: home}, false},
		{worker.LabelChange{Op: worker.LabelAdd, Key: "Network", Value: home}, false},
		{worker.LabelChange{Op: worker.LabelAdd, Key: "1a", Value: home}, false},
		{worker.LabelChange{Op: worker.LabelAdd, Key: "a/b", Value: home}, false},
		{worker.LabelChange{Op: worker.LabelAdd, Key: long + "c", Value: home}, false},
		{worker.LabelChange{Op: worker.LabelAdd, Key: network, Value: long + "c"}, false},
		{worker.LabelChange{Op: worker.LabelAdd, Key: network, Value: "a b"}, false},
		{worker.LabelChange{Op: worker.LabelAdd, Key: network, Value: "home\n"}, false},
	} {
		err := test.change.Check()
		if test.valid != (err == nil) || err != nil && !errors.Is(err, worker.ErrInvalidLabel) {
			t.Errorf("%q: %v", test.change, err)
		}
	}
}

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

	more := worker.LabelChange{Op: worker.LabelAdd, Key: "more", Value: ""}
	less := worker.LabelChange{Op: worker.LabelRemove, Key: "k0", Value: ""}

	for _, test := range []struct {
		name    string
		before  int
		changes []worker.LabelChange
		want    error
	}{
		{"just below", worker.MaxUserLabels - 2, []worker.LabelChange{more}, nil},
		{"at the bound", worker.MaxUserLabels - 1, []worker.LabelChange{more}, nil},
		{"just above", worker.MaxUserLabels, []worker.LabelChange{more}, worker.ErrTooManyLabels},
		{"one more, one less", worker.MaxUserLabels, []worker.LabelChange{more, less}, nil},
	} {
		after, err := worker.ChangeLabels(numbered(test.before), test.changes)
		if !errors.Is(err, test.want) || (err == nil) != (after != nil) ||
			len(after) > worker.MaxUserLabels {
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
		changes := rapid.SliceOfN(rapid.Custom(func(draw *rapid.T) worker.LabelChange {
			change := worker.LabelChange{
				Op: rapid.SampledFrom([]string{
					worker.LabelAdd, worker.LabelReplace, worker.LabelRemove,
				}).Draw(draw, "op"),
				Key: key.Draw(draw, "key"), Value: "",
			}
			if change.Op != worker.LabelRemove {
				change.Value = value.Draw(draw, "value")
			}

			return change
		}), 1, 4).Draw(run, "changes")
		kept := maps.Clone(before)

		want, refused := modelChanges(before, changes)
		after, err := worker.ChangeLabels(before, changes)

		if !errors.Is(err, refused) || !maps.Equal(after, want) || !maps.Equal(before, kept) {
			run.Fatalf("got %v, %v from %v, want %v, %v", after, err, before, want, refused)
		}
	})
}

// modelChanges is what ChangeLabels has to do with a few changes to a few labels.
func modelChanges(
	before map[string]string, changes []worker.LabelChange,
) (map[string]string, error) {
	after := maps.Clone(before)

	for _, change := range changes {
		_, there := after[change.Key]

		switch {
		case change.Key == "os" || change.Value == "bad value":
			return nil, worker.ErrInvalidLabel
		case change.Op == worker.LabelAdd:
			after[change.Key] = change.Value
		case !there:
			return nil, worker.ErrNoLabel
		case change.Op == worker.LabelReplace:
			after[change.Key] = change.Value
		default:
			delete(after, change.Key)
		}
	}

	return after, nil
}
