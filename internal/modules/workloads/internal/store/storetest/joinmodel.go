// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"crypto"
	"errors"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// The model of the join: what every token and worker is after each step.
type modelToken struct {
	id            string
	ends          time.Time
	used, deleted bool
	key           crypto.PublicKey
	worker        *modelWorker
}

type modelWorker struct {
	id, name string
	key      crypto.PublicKey
	removed  bool
}

type joinModel struct {
	suite   *joining
	keys    []crypto.PublicKey
	tokens  []*modelToken
	workers []*modelWorker
}

// joinSequences creates, deletes, joins, removes and joins again in any order.
func joinSequences(t *testing.T, suite *joining) {
	t.Helper()

	keys := []crypto.PublicKey{suite.newKey(t), suite.newKey(t), suite.newKey(t)}

	rapid.Check(t, func(run *rapid.T) {
		suite.empty(run.Context(), run.Fatal)

		model := &joinModel{suite: suite, keys: keys, tokens: nil, workers: nil}
		// An ID that no token has.
		model.tokens = append(model.tokens, &modelToken{
			id: typeid.New("worker_token", suite.clock.now(), [10]byte{}), ends: suite.clock.now(),
			used: false, deleted: true, key: nil, worker: nil,
		})

		run.Repeat(actions{
			"create":        model.create,
			"delete":        model.deleteToken,
			"join":          model.join,
			"remove worker": model.removeWorker,
			"wait": func(run *rapid.T) {
				steps := []time.Duration{
					time.Minute,
					4 * time.Minute,
					workloads.WorkerTokenLifetime,
				}
				suite.clock.advance(rapid.SampledFrom(steps).Draw(run, "wait"))
			},
			"": model.check,
		})
	})
}

func (model *joinModel) create(run *rapid.T) {
	token, err := model.suite.joins.CreateToken(run.Context())
	expect(run, "create", err, nil)

	model.tokens = append(model.tokens, &modelToken{
		id: token.ID, ends: model.suite.clock.now().Add(workloads.WorkerTokenLifetime),
		used: false, deleted: false, key: nil, worker: nil,
	})
}

func (model *joinModel) deleteToken(run *rapid.T) {
	token := rapid.SampledFrom(model.tokens).Draw(run, "token")

	var want error

	switch {
	case token.deleted:
		want = workloads.ErrWorkerTokenNotFound
	case token.used:
		want = workloads.ErrWorkerTokenUsed
	default:
		token.deleted = true
	}

	expect(run, "delete", model.suite.joins.DeleteToken(run.Context(), token.id), want)
}

// live returns the worker that nobody has removed and that fits.
func (model *joinModel) live(fits func(*modelWorker) bool) *modelWorker {
	for _, worker := range model.workers {
		if !worker.removed && fits(worker) {
			return worker
		}
	}

	return nil
}

// wantJoin says what a join gets, and changes the model as the join does. A nil
// worker without an error is a new one.
func (model *joinModel) wantJoin(
	token *modelToken, key crypto.PublicKey, name string,
) (*modelWorker, error) {
	switch {
	case token.deleted:
		return nil, workloads.ErrWorkerTokenRefused
	case token.used && token.key != key:
		return nil, workloads.ErrWorkerTokenUsed
	case !model.suite.clock.now().Before(token.ends):
		return nil, workloads.ErrWorkerTokenRefused
	case token.used && token.worker.removed:
		return nil, workloads.ErrRemoved
	case token.used:
		return token.worker, nil
	}

	mine := model.live(func(w *modelWorker) bool { return w.key == key })
	if model.live(func(w *modelWorker) bool { return w.name == name && w != mine }) != nil {
		return nil, workloads.ErrNameInUse
	}

	return mine, nil
}

func (model *joinModel) join(run *rapid.T) {
	token := rapid.SampledFrom(model.tokens).Draw(run, "token")
	key := rapid.SampledFrom(model.keys).Draw(run, "key")
	name := rapid.SampledFrom([]string{"a", "b", "c"}).Draw(run, "name")
	worker, want := model.wantJoin(token, key, name)

	got, err := model.suite.joins.Join(run.Context(), joinRequest(token.id, key, name))
	expect(run, "join", err, want)

	if want != nil {
		return
	}

	if worker == nil {
		for _, old := range model.workers {
			expectSame(run, "a new ID", got.ID != old.id, got.ID, "another")
		}

		worker = &modelWorker{id: got.ID, name: name, key: key, removed: false}
		model.workers = append(model.workers, worker)
	}

	if !token.used {
		worker.name = name
		token.used, token.key, token.worker = true, key, worker
	}

	expectSame(run, "worker", got.ID == worker.id && got.Name == worker.name, got, *worker)
}

func (model *joinModel) removeWorker(run *rapid.T) {
	if len(model.workers) == 0 {
		return
	}

	worker := rapid.SampledFrom(model.workers).Draw(run, "worker")

	var want error
	if worker.removed {
		want = workloads.ErrWorkerNotFound
	}

	worker.removed = true
	_, err := model.suite.first.RemoveWorker(run.Context(), worker.id, 1, false)
	expect(run, "remove", err, want)
}

// check compares every worker's row and key with the model.
func (model *joinModel) check(run *rapid.T) {
	live, err := model.suite.first.ListWorkers(run.Context())
	expect(run, "list", err, nil)

	names := map[string]string{}
	for _, record := range live {
		names[record.ID] = record.Name
	}

	want := 0

	for _, worker := range model.workers {
		key, err := model.suite.joins.Key(run.Context(), worker.id)
		if worker.removed {
			expectSame(
				run,
				"removed",
				errors.Is(err, workloads.ErrRemoved),
				err,
				workloads.ErrRemoved,
			)

			continue
		}

		want++

		expect(run, "key", err, nil)
		expectSame(run, "key", sameKey(worker.key, key), key, worker.key)
		expectSame(run, "name", names[worker.id] == worker.name, names[worker.id], worker.name)
	}

	expectSame(run, "workers", len(live) == want, len(live), want)
	expectSame(run, "tokens", model.listed(run.Context()), "the database's", "the model's")
}

// listed says whether the database has the tokens of the model, with their workers.
func (model *joinModel) listed(ctx context.Context) bool {
	listed, err := model.suite.joins.ListTokens(ctx)
	if err != nil {
		return false
	}

	workers := map[string]string{}
	for _, token := range listed {
		workers[token.ID] = token.WorkerID
	}

	want := 0

	for _, token := range model.tokens {
		if token.deleted {
			continue
		}

		want++

		worker, found := workers[token.id]
		if !found || token.used != (worker != "") || token.used && worker != token.worker.id {
			return false
		}
	}

	return want == len(listed)
}
