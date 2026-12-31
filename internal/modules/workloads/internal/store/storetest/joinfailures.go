// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"crypto"
	"errors"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

var errInjected = errors.New("the database failed")

// failingStore does the work of one step, and then fails.
type failingStore struct {
	app.JoinStore

	step string
}

func (f failingStore) LockWorkerToken(
	ctx context.Context, id string,
) (workloads.WorkerToken, error) {
	token, err := f.JoinStore.LockWorkerToken(ctx, id)

	return token, f.after("lock the token", err)
}

func (f failingStore) AddJoinedWorker(
	ctx context.Context, report workloads.Report, key []byte, at time.Time,
) (bool, error) {
	added, err := f.JoinStore.AddJoinedWorker(ctx, report, key, at)

	return added, f.after("add the worker", err)
}

func (f failingStore) RenameWorker(ctx context.Context, id, name string) error {
	return f.after("rename the worker", f.JoinStore.RenameWorker(ctx, id, name))
}

func (f failingStore) UseWorkerToken(ctx context.Context, token workloads.WorkerToken) error {
	return f.after("use the token", f.JoinStore.UseWorkerToken(ctx, token))
}

func (f failingStore) ReadWorker(
	ctx context.Context, ref string,
) (workloads.WorkerRecord, error) {
	worker, err := f.JoinStore.ReadWorker(ctx, ref)

	return worker, f.after("read the worker", err)
}

func (f failingStore) after(step string, err error) error {
	if step == f.step && err == nil {
		return errInjected
	}

	return err
}

// failedJoin checks that a join which fails at any point leaves the token unused
// and every worker as it was, and that the token then still works.
func failedJoin(t *testing.T, suite *joining) {
	t.Helper()

	known := suite.newKey(t)
	taken := suite.join(t, joinRequest(suite.token(t).ID, suite.newKey(t), "taken"))
	before := suite.join(t, joinRequest(suite.token(t).ID, known, "studio"))

	unchanged := func(token workloads.WorkerToken) {
		t.Helper()

		got, err := suite.first.ReadWorker(t.Context(), before.ID)
		must(t, err)

		if suite.count(t, allWorkers) != 2 || suite.count(t, usedRows) != 2 ||
			got.Name != before.Name {
			t.Errorf("a failed join with %s left %d workers, %d used tokens and the name %s",
				token.ID, suite.count(t, allWorkers), suite.count(t, usedRows), got.Name)
		}
	}

	token := suite.token(t)
	fresh := suite.newKey(t)

	for step, key := range map[string]crypto.PublicKey{
		"lock the token": fresh, "add the worker": fresh, "rename the worker": known,
		"use the token": fresh, "read the worker": fresh,
	} {
		broken := app.NewJoins(
			failingStore{JoinStore: suite.first.Store, step: step},
			suite.clock.now,
		)
		_, err := broken.Join(t.Context(), joinRequest(token.ID, key, "attic"))
		wantError(t, err, errInjected)
		unchanged(token)
	}

	// The name of another worker, for a new key and for a known one.
	suite.refused(t, joinRequest(token.ID, fresh, taken.Name), workloads.ErrNameInUse)
	unchanged(token)
	suite.refused(t, joinRequest(token.ID, known, taken.Name), workloads.ErrNameInUse)
	unchanged(token)

	// What the table refuses.
	bad := joinRequest(token.ID, fresh, "attic")
	bad.Version = ""
	_, err := suite.joins.Join(t.Context(), bad)
	checkRefusal(t, err, "workers_version_check")
	unchanged(token)

	suite.join(t, joinRequest(token.ID, fresh, "attic"))

	// A known key under a new name keeps its ID.
	again := suite.join(t, joinRequest(suite.token(t).ID, known, "office"))
	if again.ID != before.ID || again.Name != "office" || again.Revision != before.Revision {
		t.Errorf("got %+v, want the worker %s as office", again, before.ID)
	}
}
