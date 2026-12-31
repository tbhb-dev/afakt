// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"errors"
	"fmt"
	"maps"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/forge"
)

// The IDs that the property draws for repositories, and the odds of two adds at
// once of two repositories.
const firstID, lastID, otherOdds = 10, 19, 3

// The installations of each forge: two that are there, one that's removed, and
// one that nobody saved.
const (
	removedInstallation = "3"
	unknownInstallation = "4"
)

// checkModel adds repositories to two projects with two servers, also two at
// once, and compares each answer and the rows with a model.
func checkModel(t *testing.T, env world) {
	t.Helper()

	model := repositoryModel{
		env:          env,
		projects:     []string{env.projects.add(), env.projects.add()},
		repositories: map[string]string{},
		integrations: map[string]bool{},
		runs:         0,
	}

	rapid.Check(t, func(run *rapid.T) {
		model.runs++

		for _, name := range []string{"a", "b"} {
			address := model.address(name)
			env.first.installed(run, address, "1", forge.InstallationActive)
			env.first.installed(run, address, "2", forge.InstallationActive)
			env.first.installed(run, address, removedInstallation, forge.InstallationRemoved)
		}

		run.Repeat(map[string]func(*rapid.T){"add": model.add, "add at once": model.addAtOnce})
	})
}

// repositoryModel has each row that adds have made. Rows stay, so each run of
// the property has forges of its own.
type repositoryModel struct {
	env          world
	projects     []string
	repositories map[string]string // The project of each repository.
	integrations map[string]bool
	runs         int
}

type addition struct {
	project, address string // The forge's address in its one spelling.
	add              forge.NewRepository
}

// address is that of a forge of the present run.
func (m *repositoryModel) address(name string) string {
	return fmt.Sprintf("https://r%d-%s.test", m.runs, name)
}

// apply says whether an add alone would give this answer, and keeps its rows.
func apply(
	repositories map[string]string, integrations map[string]bool, made addition, answer error,
) bool {
	installation := made.add.InstallationExternalID
	repository := made.address + " " + made.add.ExternalID

	switch owner, taken := repositories[repository]; {
	case installation == unknownInstallation:
		return errors.Is(answer, forge.ErrInstallationUnknown)
	case installation == removedInstallation:
		return errors.Is(answer, forge.ErrInstallationRemoved)
	case taken:
		refusal, ok := errors.AsType[forge.TakenError](answer)

		return ok && refusal.SameProject == (owner == made.project)
	}

	repositories[repository] = made.project
	integrations[made.project+" "+made.address+" "+installation] = true

	return answer == nil
}

// repository draws a forge and the ID of a repository there.
func (m *repositoryModel) repository(run *rapid.T) (string, string) {
	name := rapid.SampledFrom([]string{"a", "b"}).Draw(run, "forge")

	return m.address(name), strconv.Itoa(rapid.IntRange(firstID, lastID).Draw(run, "repository"))
}

// draw draws an add of the repository.
func (m *repositoryModel) draw(run *rapid.T, address, external string) addition {
	installation := rapid.SampledFrom(
		[]string{"1", "1", "2", "2", removedInstallation, unknownInstallation},
	).Draw(run, "installation")

	return addition{
		project: rapid.SampledFrom(m.projects).Draw(run, "project"),
		address: address,
		add:     newRepository(address, installation, external),
	}
}

func (m *repositoryModel) add(run *rapid.T) {
	address, external := m.repository(run)
	m.insert(run, []addition{m.draw(run, address, external)})
}

// Two adds at once are mostly of one repository, which is where two projects
// could both get it.
func (m *repositoryModel) addAtOnce(run *rapid.T) {
	address, external := m.repository(run)
	one := m.draw(run, address, external)

	if rapid.IntRange(0, otherOdds).Draw(run, "another") == 0 {
		address, external = m.repository(run)
	}

	m.insert(run, []addition{one, m.draw(run, address, external)})
}

// insert has a server make each add, all at the same time. Their answers are
// those of the adds in some order.
func (m *repositoryModel) insert(run *rapid.T, additions []addition) {
	answers := make([]error, len(additions))

	m.env.atOnce(func(index int, one server) {
		if index < len(additions) {
			made := additions[index]
			_, answers[index] = one.repositories.Add(run.Context(), made.project, made.add)
		}
	})

	orders := [][]int{{0}}
	if len(additions) > 1 {
		orders = [][]int{{0, 1}, {1, 0}}
	}

	for _, order := range orders {
		repositories, integrations := maps.Clone(m.repositories), maps.Clone(m.integrations)
		explained := true

		for _, index := range order {
			explained = explained &&
				apply(repositories, integrations, additions[index], answers[index])
		}

		if explained {
			m.repositories, m.integrations = repositories, integrations
			m.check(run, additions)

			return
		}
	}

	run.Fatalf("no order of the adds %+v explains their answers %v", additions, answers)
}

// check counts the integrations and repositories, and finds those that the last
// adds named.
func (m *repositoryModel) check(run *rapid.T, additions []addition) {
	want := fmt.Sprintf("%d %d", len(m.integrations), len(m.repositories))

	got := m.env.first.text(run, `SELECT (SELECT count(*) FROM integrations) || ' ' ||
		(SELECT count(*) FROM repositories)`)
	if got != want {
		run.Fatalf("integrations and repositories: %s, want %s", got, want)
	}

	for _, made := range additions {
		owner, found := m.repositories[made.address+" "+made.add.ExternalID]
		record, err := m.env.second.repositories.Find(
			run.Context(),
			made.address,
			made.add.ExternalID,
		)

		switch {
		case !found:
			wantError(run, err, forge.ErrRepositoryNotFound)
		case err != nil || record.ProjectID != owner:
			run.Fatalf("found %+v, %v, want the project %s", record, err, owner)
		}
	}
}
