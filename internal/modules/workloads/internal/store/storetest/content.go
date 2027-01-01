// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// contentFixture is one database with a content service over an object store in memory.
type contentFixture struct {
	records  *Server
	database *sql.DB
	key      func(string, string) string
	objects  *objects
	service  *app.ContentService
	// parents has the workload of each instance that the fixture added.
	parents map[string]string
}

// connect gives the fixture an object store of its own, and a service over it.
func (fixture *contentFixture) connect() {
	fixture.objects = newObjects()
	deps := depending(fixture.records)
	deps.Content = fixture.objects
	fixture.service = app.NewContentService(deps, defaultProject, time.Now)
}

// Content checks the writes, the references and the sweep of stored content.
func Content(t *testing.T, store *Server, database *sql.DB, postgres bool) {
	t.Helper()

	fixture := newContentFixture(t, store, database, postgres)

	checkInterruptions(t, fixture)
	checkLateContent(t, fixture)
	Inputs(t, fixture)
}

func newContentFixture(
	t *testing.T, store *Server, database *sql.DB, postgres bool,
) *contentFixture {
	t.Helper()

	fixture := &contentFixture{
		records: store, database: database, key: databaseKey(t, postgres),
		parents: map[string]string{}, objects: nil, service: nil,
	}
	fixture.connect()

	return fixture
}

type failer interface {
	Helper()
	Fatal(args ...any)
}

// unattached creates output content with no part referring to it, so the
// sweep can take it after it expires.
func (fixture *contentFixture) unattached(
	ctx context.Context, t *testing.T, instance, data string,
) workloads.Content {
	t.Helper()

	var content workloads.Content

	now := time.Now()
	content.ID = typeid.New("workload_content", now, idbytes.New())
	content.ProjectID, content.ObjectName = defaultProject, "fixtures/"+content.ID
	content.InstanceID, content.Stream = instance, workloads.Stdout
	content.Digest, content.Size = domain.Digest([]byte(data)), int64(len(data))
	content.CreatedAt, content.WriteUntil = now, now.Add(time.Minute)

	must(t, fixture.records.BeginContent(ctx, content))
	nuid, err := fixture.objects.Put(ctx, content.ObjectName, []byte(data))
	must(t, err)
	must(t, fixture.records.CompleteContent(ctx, content.ID, nuid, now))

	return content
}

// instance adds a workload with a waiting instance, and returns the instance's ID.
func (fixture *contentFixture) instance(ctx context.Context, test failer) string {
	test.Helper()

	workloadID := typeid.New("workload", time.Now(), idbytes.New())
	instanceID := typeid.New("workload_instance", time.Now(), idbytes.New())

	err := InsertWorkload(ctx, fixture.database, fixture.key("workload", workloadID),
		fixture.key("project", defaultProject), "", "{}")
	if err == nil {
		err = InsertInstance(ctx, fixture.database, fixture.key("workload_instance", instanceID),
			fixture.key("workload", workloadID), instanceID, `["true"]`)
	}

	if err != nil {
		test.Fatal(err)
	}

	fixture.parents[instanceID] = workloadID

	return instanceID
}

// age makes content old enough for the sweep, whatever its state.
func (fixture *contentFixture) age(ctx context.Context, test failer, contentID string) {
	test.Helper()

	const (
		written = `UPDATE workload_content SET
			write_until='2026-01-01T00:00:00.000000Z' WHERE id=$1`
		available = `UPDATE workload_content SET
			available_at='2026-01-01T00:00:00.000000Z' WHERE id=$1 AND available_at IS NOT NULL`
	)

	for _, statement := range []string{written, available} {
		_, err := fixture.database.ExecContext(
			ctx,
			statement,
			fixture.key("workload_content", contentID),
		)
		if err != nil {
			test.Fatal(err)
		}
	}
}

// states counts the records of content in each state.
func (fixture *contentFixture) states(t *testing.T) map[string]int {
	t.Helper()

	rows, err := fixture.database.QueryContext(t.Context(),
		"SELECT state, count(*) FROM workload_content GROUP BY state")
	must(t, err)

	defer func() { must(t, rows.Close()) }()

	states := map[string]int{}

	for rows.Next() {
		var (
			state string
			count int
		)

		must(t, rows.Scan(&state, &count))
		states[state] = count
	}

	must(t, rows.Err())

	return states
}

// empty deletes every reference and record, for a check that counts them.
func (fixture *contentFixture) empty(t *testing.T) {
	t.Helper()

	execute(t, fixture.database, "DELETE FROM workload_output_parts")
	execute(t, fixture.database, "DELETE FROM workload_outputs")
	execute(t, fixture.database, "DELETE FROM workload_patches")
	execute(t, fixture.database, "DELETE FROM workload_content")

	fixture.connect()
}

// Each failure of the object store leaves nothing available, and the next sweep
// goes on from wherever the last one stopped.
func checkInterruptions(t *testing.T, fixture *contentFixture) {
	t.Helper()

	ctx := t.Context()

	for _, step := range []string{putBefore, putAfter} {
		fixture.empty(t)
		life := &lifecycle{fixture}
		worker := life.worker(t)
		instance := life.claimed(ctx, t, worker)
		data := "never there"
		part := part(instance, workloads.Stdout, 0, []byte(data))
		part.WorkerID = worker.id

		fixture.objects.failing(step)

		_, err := fixture.service.StoreOutput(ctx, part, strings.NewReader(data))
		wantError(t, err, errObjects)

		if states := fixture.states(t); states["available"] != 0 || states["writing"] != 0 {
			t.Errorf("%s: got the records %v", step, states)
		}

		fixture.objects.failing()
		must(t, fixture.service.Sweep(ctx))

		if fixture.objects.count() != 0 || len(fixture.states(t)) != 0 {
			t.Errorf(
				"%s: %d objects and %v records stay",
				step,
				fixture.objects.count(),
				fixture.states(t),
			)
		}
	}

	checkStoppedSweeps(t, fixture)
}

func checkStoppedSweeps(t *testing.T, fixture *contentFixture) {
	t.Helper()

	const block = `CREATE TABLE content_block
		(id $TYPE REFERENCES workload_content (id))`

	ctx := t.Context()
	fixture.empty(t)

	ref := fixture.unattached(ctx, t, fixture.instance(ctx, t), "old")

	fixture.age(ctx, t, ref.ID)

	// The sweep stops after the mark.
	fixture.objects.failing(removes)
	wantError(t, fixture.service.Sweep(ctx), errObjects)

	if fixture.objects.count() != 1 || fixture.states(t)["deleting"] != 1 {
		t.Errorf(
			"after the mark: %d objects and %v records",
			fixture.objects.count(),
			fixture.states(t),
		)
	}

	// It stops after the object: a row that the sweep doesn't know keeps the record.
	fixture.objects.failing()

	columnType := "TEXT"
	if fixture.key("project", defaultProject) != defaultProject {
		columnType = "uuid"
	}

	execute(t, fixture.database, strings.Replace(block, "$TYPE", columnType, 1))
	_, err := fixture.database.ExecContext(ctx, "INSERT INTO content_block VALUES ($1)",
		fixture.key("workload_content", ref.ID))
	must(t, err)

	err = fixture.service.Sweep(ctx)
	if err == nil {
		t.Error("the sweep deleted a record that a row refers to")
	}

	if fixture.objects.count() != 0 || fixture.states(t)["deleting"] != 1 {
		t.Errorf(
			"after the object: %d objects and %v records",
			fixture.objects.count(),
			fixture.states(t),
		)
	}

	execute(t, fixture.database, "DROP TABLE content_block")
	must(t, fixture.service.Sweep(ctx))

	if len(fixture.states(t)) != 0 {
		t.Errorf("after the record: %v", fixture.states(t))
	}
}

// A writer that misses its deadline cannot make its part available.
func checkLateContent(t *testing.T, fixture *contentFixture) {
	t.Helper()

	ctx := t.Context()
	instance := fixture.instance(ctx, t)

	var content workloads.Content

	now := time.Now()
	content.ID = typeid.New("workload_content", now, idbytes.New())
	content.ProjectID, content.ObjectName = defaultProject, "writing"
	content.InstanceID, content.Stream = instance, workloads.Stdout
	content.Digest, content.Size = domain.Digest([]byte("one")), 3
	content.CreatedAt, content.WriteUntil = now, now.Add(time.Minute)
	must(t, fixture.records.BeginContent(ctx, content))

	wantError(t, fixture.records.CompleteContent(ctx, content.ID, "2", now.Add(time.Minute)),
		workloads.ErrContentNotAvailable)
}
