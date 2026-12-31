// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// atOnce joins with every request at the same time, on both servers.
func (suite *joining) atOnce(
	t *testing.T, requests []workloads.Join,
) ([]workloads.WorkerRecord, []error) {
	t.Helper()

	servers := []*app.Joins{suite.joins, app.NewJoins(suite.second.Store, suite.clock.now)}
	workers := make([]workloads.WorkerRecord, len(requests))
	failed := make([]error, len(requests))
	start := make(chan struct{})

	var group sync.WaitGroup

	for i, request := range requests {
		group.Go(func() {
			<-start

			workers[i], failed[i] = servers[i%len(servers)].Join(t.Context(), request)
		})
	}

	close(start)
	group.Wait()

	return workers, failed
}

const joinsAtOnce = 100

// oneTokenAtOnce joins with one token and a different key and name each.
func oneTokenAtOnce(t *testing.T, suite *joining) {
	t.Helper()

	token := suite.token(t)
	requests := make([]workloads.Join, joinsAtOnce)

	for i := range requests {
		requests[i] = joinRequest(token.ID, suite.newKey(t), fmt.Sprintf("w%d", i))
	}

	_, failed := suite.atOnce(t, requests)
	winners := 0

	for _, err := range failed {
		var used *workloads.WorkerTokenUsedError

		switch {
		case err == nil:
			winners++
		case !errors.As(err, &used) || used.TokenID != token.ID:
			t.Errorf("got %v, want the used token %s", err, token.ID)
		}
	}

	if winners != 1 || suite.count(t, allWorkers) != 1 {
		t.Errorf(
			"got %d winners and %d workers from one token",
			winners,
			suite.count(t, allWorkers),
		)
	}
}

// oneKeyAtOnce joins with one key, first with one token and then with many.
func oneKeyAtOnce(t *testing.T, suite *joining) {
	t.Helper()

	for _, tokens := range []int{1, joinsAtOnce} {
		suite.empty(t.Context(), t.Fatal)

		key := suite.newKey(t)
		ids := make([]string, tokens)

		for i := range ids {
			ids[i] = suite.token(t).ID
		}

		requests := make([]workloads.Join, joinsAtOnce)
		for i := range requests {
			requests[i] = joinRequest(ids[i%tokens], key, "studio")
		}

		workers, failed := suite.atOnce(t, requests)
		must(t, errors.Join(failed...))

		for _, worker := range workers {
			if worker.ID != workers[0].ID {
				t.Fatalf("one key got the workers %s and %s", workers[0].ID, worker.ID)
			}
		}

		if got := suite.count(t, allWorkers); got != 1 || suite.count(t, usedRows) != tokens {
			t.Errorf("got %d workers and %d used tokens", got, suite.count(t, usedRows))
		}
	}
}

// oneNameAtOnce joins with a token, key and name each, where the name is the same.
func oneNameAtOnce(t *testing.T, suite *joining) {
	t.Helper()

	const several = 10

	requests := make([]workloads.Join, several)
	for i := range requests {
		requests[i] = joinRequest(suite.token(t).ID, suite.newKey(t), "studio")
	}

	_, failed := suite.atOnce(t, requests)
	winners := 0

	for _, err := range failed {
		if err == nil {
			winners++
		} else {
			wantError(t, err, workloads.ErrNameInUse)
		}
	}

	if winners != 1 || suite.count(t, usedRows) != 1 {
		t.Errorf("got %d winners and %d used tokens", winners, suite.count(t, usedRows))
	}
}
