// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"errors"
	"strconv"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/forge"
)

// adds is how many races each round has, and firstExternal is their first ID.
const adds, firstExternal = 3, 100

// checkAddsAtOnce has two servers add one repository at the same time, to one
// project and to two, through one connection and through two. Only the unique
// constraints settle adds through two, because no lock is in the way.
func checkAddsAtOnce(t *testing.T, env world) {
	t.Helper()

	env.first.saveConnection(t, forgeAddress, "1", forge.ConnectionActive)
	env.first.saveConnection(t, forgeAddress, "2", forge.ConnectionActive)

	for round := range rounds {
		one := env.projects.add().ID
		for index, race := range []struct{ project, connection string }{
			{one, "1"}, {env.projects.add().ID, "1"}, {env.projects.add().ID, "2"},
		} {
			external := external(adds*round + index)
			checkRace(t, env, [2]string{one, race.project}, [2]forge.NewRepository{
				newRepository(forgeAddress, "1", external),
				newRepository(forgeAddress, race.connection, external),
			})
		}
	}
}

func checkRace(
	t *testing.T, env world, projects [2]string, wanted [2]forge.NewRepository,
) {
	t.Helper()

	before := env.first.text(t, "SELECT count(*) FROM repositories")

	var (
		meet     sync.WaitGroup
		added    [2]forge.Repository
		failures [2]error
	)

	meet.Add(len(projects))

	env.projects.meet = &meet

	env.atOnce(func(index int, one server) {
		added[index], failures[index] = one.repositories.Add(
			t.Context(),
			projects[index],
			wanted[index],
		)
	})

	env.projects.meet = nil

	winner := 0
	if failures[0] != nil {
		winner = 1
	}

	must(t, failures[winner])

	taken, ok := errors.AsType[forge.TakenError](failures[1-winner])
	if !ok || taken.SameProject != (projects[0] == projects[1]) {
		t.Fatalf("the other add to %v: %v", projects, failures[1-winner])
	}

	found, err := env.first.repositories.Find(t.Context(), forgeAddress, wanted[0].ExternalID)
	if err != nil || found != added[winner] {
		t.Fatalf("found %+v, %v, want %+v", found, err, added[winner])
	}

	// The loser left nothing: every integration has a repository.
	const lonely = `SELECT count(*) FROM integrations AS g WHERE NOT EXISTS
		(SELECT 1 FROM repositories AS r WHERE r.integration_id=g.id)`

	if got := env.first.text(t, lonely); got != "0" {
		t.Errorf("%s integrations without a repository", got)
	}

	env.first.wantEvents(t, found.ProjectID, forge.RepositoryKind, found.ID, "1")

	if after := env.first.text(t, "SELECT count(*) FROM repositories"); after == before {
		t.Errorf("no repository was added")
	}
}

// external is an ID at a forge, apart for each number.
func external(number int) string { return strconv.Itoa(number + firstExternal) }
