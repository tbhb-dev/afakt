// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/projects"
)

// Renames of one project take turns, so no revision is lost or written twice.
func checkRenamesAtOnce(t *testing.T, env world) {
	t.Helper()

	record := env.create(t, "start")

	var next sync.WaitGroup

	const renames = 8

	failures := make([]error, renames)

	for index := range renames {
		one := env.first
		if index%2 == 1 {
			one = env.second
		}

		next.Go(func() {
			_, failures[index] = one.store.RenameProject(t.Context(), record.ID,
				"name-"+strconv.Itoa(index), operator())
		})
	}

	next.Wait()

	for _, failure := range failures {
		must(t, failure)
	}

	if got := env.read(t, record.ID); got.Revision != renames+1 {
		t.Errorf("revision %d after %d renames", got.Revision, renames)
	}

	env.wantHistory(t)
}

// model has each project that's stored. Projects stay, so each run of the property has
// names of its own.
type model struct {
	env  world
	kept []projects.Project
	runs int
}

// checkModel creates, renames, and lists projects with two servers in any order, also the
// same name at once.
func checkModel(t *testing.T, env world) {
	t.Helper()

	stored := &model{env: env, kept: nil, runs: 0}

	rapid.Check(t, func(trial *rapid.T) {
		stored.runs++
		trial.Repeat(map[string]func(*rapid.T){
			"create":         stored.create,
			"create at once": stored.createAtOnce,
			"rename":         stored.rename,
			"list":           stored.list,
		})
		env.wantHistory(trial)
	})
}

func (m *model) name(trial *rapid.T) string {
	suffix := rapid.SampledFrom([]string{"a", "a-b", "ab", "a0"}).Draw(trial, "name")

	return fmt.Sprintf("r%d-%s", m.runs, suffix)
}

func (m *model) server(trial *rapid.T) server {
	if rapid.Bool().Draw(trial, "second server") {
		return m.env.second
	}

	return m.env.first
}

func (m *model) create(trial *rapid.T) {
	m.insert(trial, []server{m.server(trial)}, m.name(trial))
}

func (m *model) createAtOnce(trial *rapid.T) {
	m.insert(trial, []server{m.env.first, m.env.second}, m.name(trial))
}

func (m *model) taken(name string) bool {
	return slices.ContainsFunc(m.kept, func(record projects.Project) bool {
		return record.Name == name
	})
}

// insert has each server create the name at the same time. One wins a free name, and
// nobody a taken one.
func (m *model) insert(trial *rapid.T, writers []server, name string) {
	want := 1
	if m.taken(name) {
		want = 0
	}

	var (
		group    sync.WaitGroup
		attempts = make([]projects.Project, len(writers))
		failures = make([]error, len(writers))
	)

	for index, writer := range writers {
		group.Go(func() {
			attempts[index], failures[index] = writer.store.CreateProject(trial.Context(), name,
				operator())
		})
	}

	group.Wait()

	wins := 0

	for index, failure := range failures {
		if failure != nil {
			wantError(trial, failure, projects.ErrNameTaken)

			continue
		}

		wins++

		m.kept = append(m.kept, attempts[index])
	}

	if wins != want {
		trial.Fatalf("%d creates of %s won, want %d", wins, name, want)
	}
}

func (m *model) rename(trial *rapid.T) {
	if len(m.kept) == 0 {
		trial.Skip("nothing to rename")
	}

	index := rapid.IntRange(0, len(m.kept)-1).Draw(trial, "project")
	name := m.name(trial)
	before := m.kept[index]

	after, err := m.server(trial).store.RenameProject(trial.Context(), before.ID, name, operator())

	switch {
	case before.Name != name && m.taken(name):
		wantError(trial, err, projects.ErrNameTaken)

		return
	case before.Name != name:
		before.Name, before.Revision, before.UpdatedAt = name, before.Revision+1, after.UpdatedAt
	}

	must(trial, err)

	if after != before {
		trial.Fatalf("renamed to %+v, want %+v", after, before)
	}

	m.kept[index] = after
}

func (m *model) list(trial *rapid.T) {
	slices.SortFunc(m.kept, func(a, b projects.Project) int {
		return strings.Compare(a.Name, b.Name)
	})
	m.env.wantList(trial, m.kept...)
}
