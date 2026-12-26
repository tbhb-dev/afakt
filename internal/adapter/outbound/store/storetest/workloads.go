// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// WorkloadStore is the contract for the independent workload resource.
type WorkloadStore interface {
	InsertWorkload(ctx context.Context, record workload.Resource) error
	ReadWorkload(ctx context.Context, identifier string) (workload.Resource, error)
	UpdateWorkloadState(
		ctx context.Context, owner workload.Owner, from, next workload.State, generation uint64,
	) error
}

// OpenSQL opens a test fixture connection and registers its cleanup.
func OpenSQL(t *testing.T, driver, path string) *sql.DB {
	t.Helper()

	database, err := sql.Open(driver, path)
	must(t, err)

	t.Cleanup(func() { must(t, database.Close()) })

	return database
}

// Workloads checks round trips, constraints and competing fenced writes.
func Workloads(t *testing.T, store, writer WorkloadStore, database *sql.DB, postgres bool) {
	t.Helper()

	now := time.Now()
	project := defaultProject
	workspace := workload.NewWorkspaceID(now, idbytes.New())
	projectKey, workspaceKey := project, workspace

	if postgres {
		var err error

		projectKey, err = typeid.UUID("project", project)
		must(t, err)

		workspaceKey, err = typeid.UUID("workspace", workspace)
		must(t, err)
	}

	const insertWorkspace = `INSERT INTO workspaces (id,project_id,disk_key_id,spec_document)
		VALUES ($1,$2,'key','{}')`

	_, err := database.ExecContext(t.Context(), insertWorkspace, workspaceKey, projectKey)
	must(t, err)

	checkStates(t, database, postgres)
	checkProjects(t, database, insertWorkspace, projectKey, postgres)

	var spec workload.WorkloadSpec

	spec.ImageRef = "image"
	spec.Labels = map[string]string{"purpose": "test"}

	resource := workload.Resource{
		Workload:  workload.NewWorkload(workload.NewID(now, idbytes.New()), workspace, spec, 1),
		ProjectID: project,
		Type:      "agent",
		Revision:  1,
	}
	orphan := resource
	orphan.ProjectID = unknownProject
	err = store.InsertWorkload(t.Context(), orphan)
	checkForeignKey(t, err, "workloads_project_id_fkey", postgres)

	must(t, store.InsertWorkload(t.Context(), resource))
	checkResource(t, store, resource)

	replacement := resource
	replacement.Workload.ID = workload.NewID(now, idbytes.New())

	err = store.InsertWorkload(t.Context(), replacement)
	if err == nil {
		t.Fatal("second live workload attached to the same workspace")
	}

	checkFence(t, store, writer, resource)
	must(t, store.InsertWorkload(t.Context(), replacement))
	checkClaims(t, store, writer, replacement)
}

func checkFence(t *testing.T, store, writer WorkloadStore, resource workload.Resource) {
	t.Helper()

	ctx := t.Context()
	owner := resource.Workload.Owner()
	from := workload.WorkloadProvisioning
	competeWorkloadState(t, store, writer, owner, from, from, owner.Generation+1)

	resource.Workload.Generation++
	resource.Revision++
	checkResource(t, store, resource)

	owner = resource.Workload.Owner()
	must(
		t,
		store.UpdateWorkloadState(
			ctx,
			owner,
			workload.WorkloadProvisioning,
			workload.Busy,
			owner.Generation,
		),
	)
	resource.Workload.State = workload.Busy
	resource.Revision++
	checkResource(t, store, resource)

	must(
		t,
		store.UpdateWorkloadState(ctx, owner, workload.Busy, workload.Lost, owner.Generation),
	)
}

// checkClaims verifies that claiming requires an idle row and the current generation.
func checkClaims(t *testing.T, store, writer WorkloadStore, resource workload.Resource) {
	t.Helper()

	ctx := t.Context()
	owner := resource.Workload.Owner()
	must(
		t,
		store.UpdateWorkloadState(
			ctx,
			owner,
			workload.WorkloadProvisioning,
			workload.Created,
			owner.Generation,
		),
	)
	resource.Workload.State = workload.Created
	resource.Revision++

	err := writer.UpdateWorkloadState(ctx, owner, workload.Idle, workload.Busy, owner.Generation)
	if !errors.Is(err, workload.ErrStaleGeneration) {
		t.Fatalf("claim before startup: %v", err)
	}

	checkResource(t, store, resource)

	must(
		t,
		store.UpdateWorkloadState(ctx, owner, workload.Created, workload.Idle, owner.Generation+1),
	)
	resource.Workload.State = workload.Idle
	resource.Workload.Generation++
	resource.Revision++

	err = writer.UpdateWorkloadState(ctx, owner, workload.Idle, workload.Busy, owner.Generation+1)
	if !errors.Is(err, workload.ErrStaleGeneration) {
		t.Fatalf("claim with stale lease: %v", err)
	}

	checkResource(t, store, resource)

	owner = resource.Workload.Owner()
	competeWorkloadState(t, store, writer, owner, workload.Idle, workload.Busy, owner.Generation)

	resource.Workload.State = workload.Busy
	resource.Revision++

	checkResource(t, store, resource)
}

func competeWorkloadState(
	t *testing.T,
	store, writer WorkloadStore,
	owner workload.Owner,
	from, next workload.State,
	generation uint64,
) {
	t.Helper()

	ctx := t.Context()
	start := make(chan struct{})

	const competitors = 2

	results := make(chan error, competitors)

	for _, competitor := range []WorkloadStore{store, writer} {
		go func() {
			<-start

			results <- competitor.UpdateWorkloadState(ctx, owner, from, next, generation)
		}()
	}

	close(start)

	first, second := <-results, <-results
	if first == nil {
		first, second = second, first
	}

	if second != nil || !errors.Is(first, workload.ErrStaleGeneration) {
		t.Fatalf("competing writes: %v, %v", first, second)
	}
}

func checkResource(t *testing.T, store WorkloadStore, want workload.Resource) {
	t.Helper()

	got, err := store.ReadWorkload(t.Context(), want.Workload.ID)
	must(t, err)

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("workload: got %+v, want %+v", got, want)
	}
}

const (
	defaultProject = "project_01kc000000e008000000000001"
	unknownProject = "project_01kc000000e008000000000002"
)

func checkProjects(t *testing.T, database *sql.DB, insert, project string, postgres bool) {
	t.Helper()

	var name string

	const defaultName = "SELECT name FROM projects WHERE id=$1 AND name='default'"
	must(t, database.QueryRowContext(t.Context(), defaultName, project).Scan(&name))

	unknown := unknownProject

	if postgres {
		var err error

		unknown, err = typeid.UUID("project", unknown)
		must(t, err)
	}

	const id = "01a00000-0000-7000-8000-000000000000"

	_, err := database.ExecContext(t.Context(), insert, id, unknown)
	checkForeignKey(t, err, "workspaces_project_id_fkey", postgres)
}

// checkForeignKey expects a refusal. SQLite doesn't name the key that failed.
func checkForeignKey(t *testing.T, err error, key string, postgres bool) {
	t.Helper()

	if !postgres {
		key = "FOREIGN KEY constraint failed"
	}

	checkRefusal(t, err, key)
}

func checkStates(t *testing.T, database *sql.DB, postgres bool) {
	t.Helper()

	var definition string

	query := "SELECT sql FROM sqlite_master WHERE name='workloads' AND type='table'"
	if postgres {
		query = `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conrelid = 'workloads'::regclass AND conname = 'workloads_state_check'`
	}

	must(t, database.QueryRowContext(t.Context(), query).Scan(&definition))

	if !postgres {
		_, definition, _ = strings.Cut(definition, "workloads_state_check")
		definition, _, _ = strings.Cut(definition, "workspace_id")
	}

	states := regexp.MustCompile("'[^']+'").FindAllString(definition, -1)
	slices.Sort(states)

	equalState := func(actual string, expected workload.State) bool {
		return strings.Trim(actual, "'") == string(expected)
	}

	if !slices.EqualFunc(states, workload.States(), equalState) {
		t.Fatalf("schema states %v, domain states %v", states, workload.States())
	}
}
