// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"io/fs"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/adapters/launchrecords"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/app"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/store"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

func TestSQLiteTaskOfALaunch(t *testing.T) {
	t.Parallel()

	taskOfALaunch(t, sqlite.Open, sqlitetest.Path(t))
}

func TestPostgreSQLTaskOfALaunch(t *testing.T) {
	t.Parallel()

	taskOfALaunch(t, postgres.Open, pgtest.Address(t))
}

func TestSQLiteNextLaunch(t *testing.T) {
	t.Parallel()

	nextLaunchOfATask(t, sqlite.Open, sqlitetest.Path(t))
}

func TestPostgreSQLNextLaunch(t *testing.T) {
	t.Parallel()

	nextLaunchOfATask(t, postgres.Open, pgtest.Address(t))
}

func TestSQLiteEarlierLaunches(t *testing.T) {
	t.Parallel()

	earlierLaunches(t, sqlite.Open, sqlitetest.Path(t))
}

func TestPostgreSQLEarlierLaunches(t *testing.T) {
	t.Parallel()

	earlierLaunches(t, postgres.Open, pgtest.Address(t))
}

// outside stands in for what a submission and a run need besides the store. Its
// workloads refuse each workload, which ends the launch.
type outside struct{ app.Workloads }

func (outside) Get(context.Context, string, models.Lookup) (models.View, error) {
	var view models.View

	view.State = models.StateReady

	return view, nil
}

func (outside) Start(context.Context, string) error  { return nil }
func (outside) Ensure(context.Context, string) error { return nil }

func (outside) CreateWorkload(
	context.Context, workloads.CreateWorkloadRequest, []byte,
) (workloads.WorkloadRecord, error) {
	return workloads.WorkloadRecord{}, workloads.ErrInvalidWorkload
}

// endless is a store that can't end a task.
type endless struct{ store.Store }

func (endless) EndTask(context.Context, agents.TaskEnd) (bool, error) { return false, errUndo }

func runner(saved app.Store) app.Runner {
	log := slog.New(slog.DiscardHandler)

	return app.Runner{
		ProjectID: taskProject, Store: saved, Workloads: outside{Workloads: nil},
		Records: launchrecords.New(nil, log), Log: log,
	}
}

func submit(t *testing.T, saved app.Store) string {
	t.Helper()

	service := app.Service{
		ProjectID: taskProject, Store: saved, Profiles: outside{Workloads: nil},
		Workflows: outside{Workloads: nil},
		Patches:   nil,
		Records:   launchrecords.New(nil, slog.New(slog.DiscardHandler)),
	}

	var launch agents.Launch

	launch.Harness, launch.LLMProfile = agents.Claude, "claude-code:primary"
	launch.ImageDigest, launch.Prompt = "sha256:"+strings.Repeat("a", 64), "go"

	launchID, err := service.Submit(t.Context(), launch)
	must(t, err)

	return launchID
}

// records reads a task and its first launch.
func records(t *testing.T, srv server, launchID string) (agents.Task, agents.LaunchRecord) {
	t.Helper()

	launch, err := srv.GetLaunch(t.Context(), taskProject, launchID)
	must(t, err)

	task, err := srv.GetTask(t.Context(), taskProject, launch.AgentID)
	must(t, err)

	return task, launch
}

// A submitted task has its record and its first launch. Both end together, and a server
// that starts again on the same database reads the same end.
func taskOfALaunch(t *testing.T, open opener, address string) {
	t.Helper()

	first := startServer(t, open, address)
	launchID := submit(t, first)

	// Safety: a launch whose task can't end doesn't end either.
	failedEnd(t, first, launchID)
	must(t, runner(first).Create(t.Context(), launchID))

	task, launch := records(t, first, launchID)
	checkEnd(t, task, launch)
	must(t, first.close())

	second := startServer(t, open, address)
	t.Cleanup(func() { must(t, second.close()) })

	read(t, second, task)

	_, again := records(t, second, launchID)
	if !reflect.DeepEqual(again.Result, launch.Result) {
		t.Errorf("after a restart: %+v, want %+v", again.Result, launch.Result)
	}
}

// failedEnd ends a submitted launch with a store that can't end its task, and checks
// that both are as they were.
func failedEnd(t *testing.T, srv server, launchID string) {
	t.Helper()

	err := runner(endless{Store: srv.Store}).Create(t.Context(), launchID)
	if err == nil {
		t.Error("an end without its task's end")
	}

	task, launch := records(t, srv, launchID)
	if task.State != agents.TaskQueued || task.LaunchID != launchID ||
		launch.AgentID != task.AgentID || launch.Ended() {
		t.Fatalf("after a failed end: %+v and %+v", task, launch)
	}
}

func checkEnd(t *testing.T, task agents.Task, launch agents.LaunchRecord) {
	t.Helper()

	want := task
	want.State, want.Outcome = agents.TaskEnded, launch.Result.Outcome
	want.Reason, want.ExitCode = launch.Result.Reason, launch.Result.ExitCode

	if !reflect.DeepEqual(task, want) || task.EndedAt.IsZero() ||
		task.Outcome != agents.Failed || task.Reason != "workload-not-started" {
		t.Errorf("ended %+v and %+v", task, launch)
	}
}

// A task has one launch that runs at the most, and names its newest one. A launch that
// another one continues shows that one.
func nextLaunchOfATask(t *testing.T, open opener, address string) {
	t.Helper()

	srv := startServer(t, open, address)
	t.Cleanup(func() { must(t, srv.close()) })

	launchID := submit(t, srv)
	_, next := records(t, srv, launchID)
	next.Launch.LaunchID = nextLaunch
	insert := func(ctx context.Context) error { return srv.InsertLaunch(ctx, next) }

	if srv.inTx(t.Context(), insert) == nil {
		t.Error("a second launch that runs")
	}

	var result agents.Result

	result.LaunchID, result.Outcome = launchID, agents.Lost
	_, err := srv.EndLaunch(t.Context(), result)
	must(t, err)
	must(t, srv.inTx(t.Context(), insert))

	// Nothing of the server says yet that a launch continues another.
	execute(t, srv, `UPDATE agent_launches SET continued_by_agent_launch_id=$1 WHERE id=$2`,
		storedID(t, srv, "agent_launch", nextLaunch),
		storedID(t, srv, "agent_launch", launchID))

	task, earlier := records(t, srv, launchID)
	if task.LaunchID != nextLaunch || earlier.Result.ContinuedBy != nextLaunch {
		t.Errorf("%+v and %+v", task, earlier)
	}

	// The end of an earlier launch isn't the task's.
	var end agents.TaskEnd

	end.LaunchID, end.Outcome = launchID, agents.Lost

	ended, err := srv.end(t.Context(), end)
	if ended || err != nil {
		t.Errorf("an end by an earlier launch: %v, %v", ended, err)
	}
}

// The migrations apply to a database that has launches from before tasks. Those have
// none, and one that runs still ends.
func earlierLaunches(t *testing.T, open opener, address string) {
	t.Helper()

	old, err := open(t.Context(), address, migrationsWithout(t, "_add_agent_launch_task.sql"))
	must(t, err)

	var saved server

	saved.handle = old.For("agents")
	execute(t, saved, `INSERT INTO agent_launches (id, project_id, request, created_at, state)
		VALUES ($1,$2,'{}',$3,'running')`,
		storedID(t, saved, "agent_launch", taskLaunch),
		storedID(t, saved, "project", taskProject), saved.handle.TimeValue(time.Now()))
	must(t, old.Close())

	srv := startServer(t, open, address)
	t.Cleanup(func() { must(t, srv.close()) })

	must(t, runner(srv).Create(t.Context(), taskLaunch))

	launch, err := srv.GetLaunch(t.Context(), taskProject, taskLaunch)
	must(t, err)

	if !launch.Ended() || launch.AgentID != "" {
		t.Errorf("an earlier launch: %+v", launch)
	}
}

// migrationsWithout is the module's set of migrations without the files that end in
// suffix.
func migrationsWithout(t *testing.T, suffix string) fs.FS {
	t.Helper()

	all, kept := store.Migrations(), fstest.MapFS{}

	names, err := fs.Glob(all, "*/*.sql")
	must(t, err)

	for _, name := range names {
		data, err := fs.ReadFile(all, name)
		must(t, err)

		if !strings.HasSuffix(name, suffix) {
			file := new(fstest.MapFile)
			file.Data = data
			kept[name] = file
		}
	}

	return kept
}

func storedID(t *testing.T, srv server, prefix, identifier string) string {
	t.Helper()

	key, err := srv.handle.ID(prefix, identifier)
	must(t, err)

	return key
}

func execute(t *testing.T, srv server, statement string, args ...any) {
	t.Helper()

	querier, err := srv.handle.Querier(t.Context())
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	_, err = querier.ExecContext(t.Context(), statement, args...)
	must(t, err)
}
