// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/integration"
)

// The IDs that the property draws for repositories, the odds of two adds of two
// repositories, the time in which each add ends, and how long the property waits
// for the adds, whatever their writers do.
const (
	firstID, lastID, otherOdds = 10, 19, 3
	addDeadline                = 10 * time.Second
	waitLimit                  = 10 * time.Second
)

// RepositoryProperties adds repositories to two projects with two stores, also
// two at once, and compares each answer and the rows with a model. The database
// has no other contract's rows.
func RepositoryProperties(t *testing.T, store, writer RepositoryStore, database *sql.DB) {
	t.Helper()

	model := repositoryModel{
		stores:   []RepositoryStore{store, writer},
		projects: nil,
		rows:     rowSet{},
		database: database,
		runs:     0,
	}

	for _, name := range []string{"one", "two"} {
		record, err := store.InsertProject(t.Context(), name, operator())
		must(t, err)

		model.projects = append(model.projects, record.ID)
	}

	rapid.Check(t, func(run *rapid.T) {
		model.runs++
		run.Repeat(actions{"add": model.add, "add at once": model.addAtOnce})
		checkRepositoryHistory(run, database)
	})
}

// rowSet has a key for each row of the four tables, which starts with the kind.
// A connection has its kind of forge, and a repository its project.
type rowSet map[string]string

type addition struct {
	project, forge string // The forge's address in its one spelling.
	add            integration.NewRepository
}

// apply says whether an add alone would give this answer, and adds its rows.
func (r rowSet) apply(made addition, answer error) bool {
	connection := "connection " + made.forge
	repository := "repository " + made.forge + " " + made.add.ExternalID
	installation := made.forge + " " + made.add.Installation.ExternalID

	if kind, found := r[connection]; found && kind != made.add.Installation.Forge.Kind {
		return errors.Is(answer, integration.ErrInvalid)
	}

	if owner, taken := r[repository]; taken {
		refusal, ok := errors.AsType[integration.TakenError](answer)

		return ok && refusal.SameProject == (owner == made.project)
	}

	r[connection], r[repository] = made.add.Installation.Forge.Kind, made.project
	r["installation "+installation], r["integration "+made.project+" "+installation] = "", ""

	return answer == nil
}

func (r rowSet) counts() string {
	found := map[string]int{}

	for key := range r {
		kind, _, _ := strings.Cut(key, " ")
		found[kind]++
	}

	return fmt.Sprintf("%d %d %d %d ", found["connection"], found["installation"],
		found["integration"], found["repository"])
}

// repositoryModel has each row that's stored. Rows stay, so each run of the
// property has forges of its own.
type repositoryModel struct {
	stores   []RepositoryStore
	projects []string
	rows     rowSet
	database *sql.DB
	runs     int
}

// repository draws a forge and the ID of a repository there.
func (m *repositoryModel) repository(run *rapid.T) (string, string) {
	forge := rapid.SampledFrom([]string{"a", "b"}).Draw(run, "forge")

	return fmt.Sprintf("r%d-%s.test", m.runs, forge),
		strconv.Itoa(rapid.IntRange(firstID, lastID).Draw(run, "repository"))
}

// draw draws an add of the repository, with a spelling of its forge's address.
func (m *repositoryModel) draw(run *rapid.T, forge, external string) addition {
	spelling := rapid.SampledFrom([]string{"https://%s", "HTTPS://%s:443/", "https://%s/"}).
		Draw(run, "spelling")
	drawn := addition{
		project: *pick(run, "project", m.projects),
		forge:   "https://" + forge,
		add: newRepository(fmt.Sprintf(spelling, forge),
			rapid.SampledFrom([]string{"1", "2"}).Draw(run, "installation"), external),
	}
	drawn.add.Installation.Forge.Kind = rapid.SampledFrom(
		[]string{forgeKind, forgeKind, forgeKind, "other"},
	).Draw(run, "kind")

	return drawn
}

func (m *repositoryModel) add(run *rapid.T) {
	forge, external := m.repository(run)
	m.insert(
		run,
		[]RepositoryStore{*pick(run, "store", m.stores)},
		[]addition{m.draw(run, forge, external)},
	)
}

// Two adds at once are mostly of one repository, which is where two projects
// could both get it.
func (m *repositoryModel) addAtOnce(run *rapid.T) {
	forge, external := m.repository(run)
	one := m.draw(run, forge, external)

	if rapid.IntRange(0, otherOdds).Draw(run, "another") == 0 {
		forge, external = m.repository(run)
	}

	m.insert(run, m.stores, []addition{one, m.draw(run, forge, external)})
}

// insert has each store make its add at the same time. All of them end within
// ten seconds, and their answers are those of the adds in some order.
func (m *repositoryModel) insert(run *rapid.T, stores []RepositoryStore, additions []addition) {
	ctx, cancel := context.WithTimeout(run.Context(), addDeadline)
	defer cancel()

	var (
		group   sync.WaitGroup
		answers = make([]error, len(additions))
	)

	for index, made := range additions {
		group.Go(func() {
			_, answers[index] = stores[index].AddRepository(ctx, made.project, made.add, time.Now())
		})
	}

	// A writer that ignores the end of its context would keep Wait from returning.
	done := make(chan struct{})

	go func() {
		defer close(done)

		group.Wait()
	}()

	select {
	case <-done:
	case <-time.After(waitLimit):
		run.Fatalf("adds %+v didn't end within %s", additions, waitLimit)
	}

	orders := [][]int{{0}}
	if len(additions) > 1 {
		orders = [][]int{{0, 1}, {1, 0}}
	}

	for _, order := range orders {
		rows, explained := maps.Clone(m.rows), true

		for _, index := range order {
			explained = explained && rows.apply(additions[index], answers[index])
		}

		if explained {
			m.rows = rows
			m.check(run, additions)

			return
		}
	}

	run.Logf("adds %+v answered %v", additions, answers)
	run.Fatalf("no order of the adds explains their answers")
}

// check counts the rows of the four tables, and finds the repositories that the
// last adds named.
func (m *repositoryModel) check(run *rapid.T, additions []addition) {
	got := rowCounts(run, m.database)
	expectSame(run, "rows", strings.HasPrefix(got, m.rows.counts()), got, m.rows.counts())

	for _, made := range additions {
		owner, found := m.rows["repository "+made.forge+" "+made.add.ExternalID]

		record, err := (*pick(run, "reader", m.stores)).FindRepository(
			run.Context(), made.add.Installation.Forge.Address, made.add.ExternalID,
		)
		if !found {
			expect(run, "find", err, integration.ErrNotFound)

			continue
		}

		expect(run, "find", err, nil)
		expectSame(run, "find", record.ProjectID == owner, record.ProjectID, owner)
	}
}
