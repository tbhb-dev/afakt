// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"slices"
	"testing"
)

func TestWalk(t *testing.T) {
	t.Parallel()

	// Each process is its parent's ID, and then when it started.
	for name, test := range map[string]struct {
		all  map[int][2]int // Process 9 asks, and a process that isn't here can't be read.
		want []int
	}{
		"the asking one can't be read": {map[int][2]int{}, nil},
		"a parent that's gone":         {map[int][2]int{9: {8}, 8: {7}}, []int{8}},
		"no parent":                    {map[int][2]int{9: {0}, 0: {}}, nil},
		"itself":                       {map[int][2]int{9: {9}}, nil},
		"a loop":                       {map[int][2]int{9: {8}, 8: {7}, 7: {8}}, []int{8, 7}},
		// Windows gave the dead parent's ID to a process that started later.
		"only the parent's ID": {
			map[int][2]int{9: {8, 30}, 8: {7, 20}, 7: {6, 25}, 6: {0, 1}},
			[]int{8},
		},
		"a parent of the same instant": {map[int][2]int{9: {8, 30}, 8: {0, 30}}, []int{8}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found := walk(9, func(id int) (entry, bool) {
				each, ok := test.all[id]

				return entry{parent: each[0], names: nil, started: int64(each[1])}, ok
			})

			got := make([]int, 0, len(found))
			for _, each := range found {
				got = append(got, each.ID)
			}

			if !slices.Equal(got, test.want) {
				t.Errorf("parents = %v, want %v", got, test.want)
			}
		})
	}

	found := walk(40, func(id int) (entry, bool) {
		return entry{parent: id - 1, names: nil, started: 0}, true
	})
	if len(found) != 32 || found[0].ID != 39 || found[31].ID != 8 {
		t.Errorf("of 39 parents, got %v", found)
	}
}

func TestNamed(t *testing.T) {
	t.Parallel()

	got := named("claude", "", "1.2.3", "claude")
	if want := []string{"claude", "1.2.3"}; !slices.Equal(got, want) {
		t.Errorf("named = %q, want %q", got, want)
	}
}
