// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"crypto"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// joinClock is a clock that a check sets, so that none waits for a token's end.
type joinClock struct {
	mu sync.Mutex
	at time.Time
}

func newJoinClock() *joinClock {
	return &joinClock{mu: sync.Mutex{}, at: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)}
}

func (c *joinClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.at
}

func (c *joinClock) advance(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.at = c.at.Add(by)
}

// joining is what the checks of worker tokens and the join share.
type joining struct {
	// newKey makes a lasting key, which only a test file may do.
	newKey        func(*testing.T) crypto.PublicKey
	first, second *Server
	database      *sql.DB
	clock         *joinClock
	joins         *app.Joins
}

// Joins checks worker tokens and the join on an empty database.
func Joins(t *testing.T, fresh Database, newKey func(*testing.T) crypto.PublicKey) {
	t.Helper()

	clock := newJoinClock()
	first := fresh.Open(t)
	j := &joining{
		first: first, second: fresh.Open(t), database: OpenSQL(t, fresh.Driver, fresh.Path),
		clock: clock, joins: app.NewJoins(first.Store, clock.now), newKey: newKey,
	}

	for _, check := range []struct {
		name string
		run  func(*testing.T, *joining)
	}{
		{"columns", tokenColumns},
		{"tokens", tokenList},
		{"one token at once", oneTokenAtOnce},
		{"one key at once", oneKeyAtOnce},
		{"one name at once", oneNameAtOnce},
		{"a failed join", failedJoin},
		{"a removed worker", removedWorker},
		{"no takeover", noTakeover},
		{"the end of a token", tokenEnd},
		{"sequences", joinSequences},
		{"the new worker", newWorker}, // Last, because its workload stays.
	} {
		t.Run(check.name, func(t *testing.T) {
			j.empty(t.Context(), t.Fatal)
			check.run(t, j)
		})
	}
}

func (j *joining) empty(ctx context.Context, fail func(...any)) {
	for _, statement := range []string{"DELETE FROM worker_tokens", "DELETE FROM workers"} {
		_, err := j.database.ExecContext(ctx, statement)
		if err != nil {
			fail(err)
		}
	}
}

func (j *joining) token(t *testing.T) workloads.WorkerToken {
	t.Helper()

	token, err := j.joins.CreateToken(t.Context())
	must(t, err)

	return token
}

func (j *joining) join(t *testing.T, request workloads.Join) workloads.WorkerRecord {
	t.Helper()

	worker, err := j.joins.Join(t.Context(), request)
	must(t, err)

	return worker
}

func (j *joining) refused(t *testing.T, request workloads.Join, want error) {
	t.Helper()

	worker, err := j.joins.Join(t.Context(), request)
	wantError(t, err, want)

	if worker.ID != "" {
		t.Errorf("a refused join returned the worker %s", worker.ID)
	}
}

// count returns the number of rows that a query counts.
func (j *joining) count(t *testing.T, query string) int {
	t.Helper()

	var found int

	must(t, j.database.QueryRowContext(t.Context(), query).Scan(&found))

	return found
}

const (
	allWorkers = "SELECT count(*) FROM workers"
	usedTokens = "SELECT count(*) FROM worker_tokens WHERE used_at IS NOT NULL"
)

func joinRequest(tokenID string, key crypto.PublicKey, name string) workloads.Join {
	return workloads.Join{
		TokenID: tokenID, LastingKey: key, Name: name, Version: "test",
		OS: macOS, Architecture: macArch, Hypervisor: "vz",
	}
}

// tokenColumns checks that no column can hold a signed token or a hash of one.
func tokenColumns(t *testing.T, j *joining) {
	t.Helper()

	rows, err := j.database.QueryContext(t.Context(), "SELECT * FROM worker_tokens")
	must(t, err)

	defer func() { must(t, rows.Close()) }()

	got, err := rows.Columns()
	must(t, err)
	must(t, rows.Err())
	slices.Sort(got)

	const want = "created_at expires_at id lasting_public_key updated_at used_at worker_id"
	if strings.Join(got, " ") != want {
		t.Errorf("got the columns %v, want %s", got, want)
	}
}

func tokenList(t *testing.T, j *joining) {
	t.Helper()

	ctx := t.Context()
	first := j.token(t)

	if first.ExpiresAt.Sub(first.CreatedAt) != 5*time.Minute || !first.CreatedAt.Equal(j.clock.now()) {
		t.Errorf("got a token from %s until %s", first.CreatedAt, first.ExpiresAt)
	}

	// A random ID has the version 4, which the database's form shows.
	uuid, err := typeid.UUID("worker_token", first.ID)
	must(t, err)

	if uuid[14] != '4' {
		t.Errorf("got the ID %s, want one of version 4", uuid)
	}

	j.clock.advance(time.Second)

	second := j.token(t)
	worker := j.join(t, joinRequest(second.ID, j.newKey(t), "studio"))

	listed, err := j.joins.ListTokens(ctx)
	must(t, err)

	if len(listed) != 2 || listed[0].ID != first.ID || listed[0].WorkerID != "" ||
		!listed[0].UsedAt.IsZero() || !listed[0].ExpiresAt.Equal(first.ExpiresAt) ||
		listed[1].ID != second.ID || listed[1].WorkerID != worker.ID ||
		!listed[1].UsedAt.Equal(j.clock.now()) {
		t.Errorf("got the tokens %+v", listed)
	}

	wantError(t, j.joins.DeleteToken(ctx, second.ID), workloads.ErrWorkerTokenUsed)
	must(t, j.joins.DeleteToken(ctx, first.ID))
	wantError(t, j.joins.DeleteToken(ctx, first.ID), workloads.ErrWorkerTokenNotFound)
	wantError(t, j.joins.DeleteToken(ctx, "none"), workloads.ErrWorkerTokenNotFound)
	j.refused(t, joinRequest(first.ID, j.newKey(t), "attic"), workloads.ErrWorkerTokenRefused)

	if left := j.count(t, "SELECT count(*) FROM worker_tokens"); left != 1 {
		t.Errorf("got %d tokens, want the used one", left)
	}
}

// atOnce joins with every request at the same time, on both servers.
func (j *joining) atOnce(
	t *testing.T, requests []workloads.Join,
) ([]workloads.WorkerRecord, []error) {
	t.Helper()

	servers := []*app.Joins{j.joins, app.NewJoins(j.second.Store, j.clock.now)}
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
func oneTokenAtOnce(t *testing.T, j *joining) {
	t.Helper()

	token := j.token(t)
	requests := make([]workloads.Join, joinsAtOnce)

	for i := range requests {
		requests[i] = joinRequest(token.ID, j.newKey(t), fmt.Sprintf("w%d", i))
	}

	_, failed := j.atOnce(t, requests)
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

	if winners != 1 || j.count(t, allWorkers) != 1 {
		t.Errorf("got %d winners and %d workers from one token", winners, j.count(t, allWorkers))
	}
}

// oneKeyAtOnce joins with one key, first with one token and then with many.
func oneKeyAtOnce(t *testing.T, j *joining) {
	t.Helper()

	for _, tokens := range []int{1, joinsAtOnce} {
		j.empty(t.Context(), t.Fatal)

		key := j.newKey(t)
		ids := make([]string, tokens)

		for i := range ids {
			ids[i] = j.token(t).ID
		}

		requests := make([]workloads.Join, joinsAtOnce)
		for i := range requests {
			requests[i] = joinRequest(ids[i%tokens], key, "studio")
		}

		workers, failed := j.atOnce(t, requests)
		must(t, errors.Join(failed...))

		for _, worker := range workers {
			if worker.ID != workers[0].ID {
				t.Fatalf("one key got the workers %s and %s", workers[0].ID, worker.ID)
			}
		}

		if got := j.count(t, allWorkers); got != 1 || j.count(t, usedTokens) != tokens {
			t.Errorf("got %d workers and %d used tokens", got, j.count(t, usedTokens))
		}
	}
}

// oneNameAtOnce joins with a token, key and name each, where the name is the same.
func oneNameAtOnce(t *testing.T, j *joining) {
	t.Helper()

	const several = 10

	requests := make([]workloads.Join, several)
	for i := range requests {
		requests[i] = joinRequest(j.token(t).ID, j.newKey(t), "studio")
	}

	_, failed := j.atOnce(t, requests)
	winners := 0

	for _, err := range failed {
		if err == nil {
			winners++
		} else {
			wantError(t, err, workloads.ErrNameInUse)
		}
	}

	if winners != 1 || j.count(t, usedTokens) != 1 {
		t.Errorf("got %d winners and %d used tokens", winners, j.count(t, usedTokens))
	}
}

var errInjected = errors.New("the database failed")

// failingStore does the work of one step, and then fails.
type failingStore struct {
	app.JoinStore

	step string
}

func (f failingStore) after(step string, err error) error {
	if step == f.step && err == nil {
		return errInjected
	}

	return err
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

// failedJoin checks that a join which fails at any point leaves the token unused
// and every worker as it was, and that the token then still works.
func failedJoin(t *testing.T, j *joining) {
	t.Helper()

	ctx := t.Context()
	known := j.newKey(t)
	taken := j.join(t, joinRequest(j.token(t).ID, j.newKey(t), "taken"))
	before := j.join(t, joinRequest(j.token(t).ID, known, "studio"))

	unchanged := func(token workloads.WorkerToken) {
		t.Helper()

		got, err := j.first.ReadWorker(ctx, before.ID)
		must(t, err)

		if j.count(t, allWorkers) != 2 || j.count(t, usedTokens) != 2 || got.Name != before.Name {
			t.Errorf("a failed join with %s left %d workers, %d used tokens and the name %s",
				token.ID, j.count(t, allWorkers), j.count(t, usedTokens), got.Name)
		}
	}

	token := j.token(t)
	fresh := j.newKey(t)

	for step, key := range map[string]crypto.PublicKey{
		"lock the token": fresh, "add the worker": fresh, "rename the worker": known,
		"use the token": fresh, "read the worker": fresh,
	} {
		broken := app.NewJoins(failingStore{JoinStore: j.first.Store, step: step}, j.clock.now)
		_, err := broken.Join(ctx, joinRequest(token.ID, key, "attic"))
		wantError(t, err, errInjected)
		unchanged(token)
	}

	// The name of another worker, for a new key and for a known one.
	j.refused(t, joinRequest(token.ID, fresh, taken.Name), workloads.ErrNameInUse)
	unchanged(token)
	j.refused(t, joinRequest(token.ID, known, taken.Name), workloads.ErrNameInUse)
	unchanged(token)

	// What the table refuses.
	bad := joinRequest(token.ID, fresh, "attic")
	bad.Version = ""
	_, err := j.joins.Join(ctx, bad)
	checkRefusal(t, err, "workers_version_check")
	unchanged(token)

	j.join(t, joinRequest(token.ID, fresh, "attic"))

	// A known key under a new name keeps its ID.
	again := j.join(t, joinRequest(j.token(t).ID, known, "office"))
	if again.ID != before.ID || again.Name != "office" || again.Revision != before.Revision {
		t.Errorf("got %+v, want the worker %s as office", again, before.ID)
	}
}

func (j *joining) remove(t *testing.T, id string) {
	t.Helper()

	_, err := j.first.RemoveWorker(t.Context(), id, 1, false)
	must(t, err)
}

func (j *joining) wantKey(t *testing.T, workerID string, want crypto.PublicKey, refused error) {
	t.Helper()

	got, err := j.joins.Key(t.Context(), workerID)
	if refused != nil {
		wantError(t, err, refused)
	} else {
		must(t, err)
	}

	if (want == nil) != (got == nil) || want != nil && !sameKey(want, got) {
		t.Errorf("got the key %v of %s, want %v", got, workerID, want)
	}
}

func sameKey(a, b crypto.PublicKey) bool {
	comparable, ok := a.(interface{ Equal(other crypto.PublicKey) bool })

	return ok && comparable.Equal(b)
}

func removedWorker(t *testing.T, j *joining) {
	t.Helper()

	key := j.newKey(t)
	token := j.token(t)
	old := j.join(t, joinRequest(token.ID, key, "studio"))

	j.wantKey(t, old.ID, key, nil)
	j.remove(t, old.ID)
	j.wantKey(t, old.ID, nil, workloads.ErrRemoved)

	// Its token is used, so it gives nothing, although it hasn't ended.
	j.refused(t, joinRequest(token.ID, key, "studio"), workloads.ErrRemoved)

	back := j.join(t, joinRequest(j.token(t).ID, key, "studio"))
	if back.ID == old.ID {
		t.Error("a removed worker came back with its ID")
	}

	j.wantKey(t, back.ID, key, nil)
	j.wantKey(t, old.ID, nil, workloads.ErrRemoved)

	// Now one row of the key is live, and one removed.
	if again := j.join(t, joinRequest(j.token(t).ID, key, "studio")); again.ID != back.ID {
		t.Errorf("got %s, want %s", again.ID, back.ID)
	}

	j.wantKey(t, typeid.New("worker", j.clock.now(), [10]byte{1}), nil, workloads.ErrWorkerNotFound)
	j.wantKey(t, "none", nil, workloads.ErrWorkerNotFound)
}

func noTakeover(t *testing.T, j *joining) {
	t.Helper()

	ctx := t.Context()
	key := j.newKey(t)
	live := j.join(t, joinRequest(j.token(t).ID, key, "studio"))

	other := joinRequest(j.token(t).ID, j.newKey(t), "studio")
	other.Version, other.OS, other.Architecture, other.Hypervisor = "new", "linux", "amd64", "kvm"
	j.refused(t, other, workloads.ErrNameInUse)

	got, err := j.first.ReadWorker(ctx, live.ID)
	must(t, err)

	if got.Name != live.Name || got.Version != live.Version || got.OS != live.OS ||
		!got.ReportedAt.Equal(live.ReportedAt) || j.count(t, allWorkers) != 1 {
		t.Errorf("another key changed %+v to %+v", live, got)
	}

	j.wantKey(t, live.ID, key, nil)

	// A worker that registers with its first report has no key to take over.
	legacy := sample(workerPrefix+"1", "legacy")
	must(t, j.first.SaveWorkerReport(ctx, legacy))
	j.wantKey(t, legacy.ID, nil, workloads.ErrWorkerNotFound)
	j.refused(t, joinRequest(j.token(t).ID, j.newKey(t), "legacy"), workloads.ErrNameInUse)
}

func tokenEnd(t *testing.T, j *joining) {
	t.Helper()

	key, other := j.newKey(t), j.newKey(t)
	used, unused := j.token(t), j.token(t)
	worker := j.join(t, joinRequest(used.ID, key, "studio"))

	j.clock.advance(workloads.WorkerTokenLifetime - time.Microsecond)

	if again := j.join(t, joinRequest(used.ID, key, "studio")); again.ID != worker.ID {
		t.Errorf("got %s, want %s", again.ID, worker.ID)
	}

	j.clock.advance(time.Microsecond)
	j.refused(t, joinRequest(used.ID, key, "studio"), workloads.ErrWorkerTokenRefused)
	j.refused(t, joinRequest(unused.ID, other, "attic"), workloads.ErrWorkerTokenRefused)
	j.refused(t, joinRequest(used.ID, other, "attic"), workloads.ErrWorkerTokenUsed)

	for _, unknown := range []string{"none", typeid.New("worker_token", j.clock.now(), [10]byte{1})} {
		j.refused(t, joinRequest(unknown, other, "attic"), workloads.ErrWorkerTokenRefused)
	}
}

// newWorker checks that a worker without a report gets nothing, and that its
// first report finds its row.
func newWorker(t *testing.T, j *joining) {
	t.Helper()

	ctx := t.Context()
	key := j.newKey(t)
	worker := j.join(t, joinRequest(j.token(t).ID, key, "studio"))
	none := workloads.WorkerResources{CPUs: 0, MemoryBytes: 0, Workloads: 0}

	if worker.Capacity != none || worker.Allocatable != none || worker.Version != "test" ||
		worker.OS != macOS || worker.Architecture != macArch || worker.Hypervisor != "vz" {
		t.Errorf("got the worker %+v", worker)
	}

	got := worker.ConditionAt(worker.ReportedAt, "test")
	if got != (workloads.Condition{Status: workloads.ReadyFalse, Reason: workloads.NoReports}) {
		t.Errorf("got the condition %+v", got)
	}

	_, err := j.first.reports.CreateWorkload(ctx, createRequest("waiting"))
	must(t, err)

	reserved, err := j.first.reports.ReserveNext(ctx, worker.ID)
	must(t, err)

	if reserved {
		t.Error("a worker without a report got a start")
	}

	report := sample(worker.ID, "studio")
	report.Version, report.Complete, report.NotReadyReason = "test", true, ""
	must(t, j.first.SaveWorkerReport(ctx, report))

	reported, err := j.first.ReadWorker(ctx, worker.ID)
	must(t, err)

	if reported.Allocatable != report.Allocatable || j.count(t, allWorkers) != 1 ||
		j.count(t, "SELECT count(*) FROM workload_starts WHERE state='reserved'") != 1 {
		t.Errorf("after its first report, got %+v", reported)
	}

	j.wantKey(t, worker.ID, key, nil)
	_, err = j.first.RemoveWorker(ctx, worker.ID, 1, true)
	must(t, err)

	report.Sequence++
	wantError(t, j.first.SaveWorkerReport(ctx, report), workloads.ErrRemoved)

}
