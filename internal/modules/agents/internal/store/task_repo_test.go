// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

const (
	taskProject  = "project_01kc000000e008000000000001"
	otherProject = "project_01kc000000e008000000000002"
	taskID       = "agent_01kc000000e008000000000001"
	unknownTask  = "agent_01kc000000e008000000000009"
	taskLaunch   = "agent_launch_01kc000000e008000000000001"
	nextLaunch   = "agent_launch_01kc000000e008000000000002"
)

var errUndo = errors.New("undo")

func TestSQLiteTasks(t *testing.T) {
	t.Parallel()

	tasks(t, sqlite.Open, sqlitetest.Path(t))
}

func TestPostgreSQLTasks(t *testing.T) {
	t.Parallel()

	tasks(t, postgres.Open, pgtest.Address(t))
}

// server is one server's store, with the transactions that its caller holds.
type server struct {
	store.Store

	handle *database.Handle

	inTx  func(context.Context, func(context.Context) error) error
	close func() error
}

func startServer(t *testing.T, open opener, address string) server {
	t.Helper()

	opened, err := open(t.Context(), address, store.Migrations())
	must(t, err)

	handle := opened.For("agents")

	return server{
		Store: store.New(handle), handle: handle, inTx: handle.InTx, close: opened.Close,
	}
}

// end ends a task in a transaction of its own.
func (s server) end(ctx context.Context, end agents.TaskEnd) (bool, error) {
	var ended bool

	err := s.inTx(ctx, func(ctx context.Context) error {
		var err error

		ended, err = s.EndTask(ctx, end)

		return err
	})

	return ended, err
}

// tasks checks the store of tasks on one empty database.
func tasks(t *testing.T, open opener, address string) {
	t.Helper()

	first, other := startServer(t, open, address), startServer(t, open, address)

	var want agents.Task

	want.AgentID, want.ProjectID, want.LaunchID = taskID, taskProject, taskLaunch
	want.State, want.CreatedAt = agents.TaskQueued, time.Date(2026, 1, 2, 3, 4, 5, 6000, time.UTC)
	end := agents.TaskEnd{
		LaunchID: taskLaunch, Outcome: agents.Failed, Reason: "harness-failed", ExitCode: new(3),
	}

	create(t, first, want)
	read(t, first, want)
	refused(t, first, want, end)
	race(t, first, other, end)

	got, err := first.GetTask(t.Context(), taskProject, taskID)
	must(t, err)

	if got.EndedAt.IsZero() {
		t.Error("an ended task without its time")
	}

	want.State, want.EndedAt = agents.TaskEnded, got.EndedAt
	want.Outcome, want.Reason, want.ExitCode = end.Outcome, end.Reason, end.ExitCode
	read(t, first, want)
	must(t, first.close())
	must(t, other.close())

	// After a restart, the record reads the same, and a later end changes nothing.
	second := startServer(t, open, address)
	t.Cleanup(func() { must(t, second.close()) })

	read(t, second, want)

	end.Outcome, end.Reason, end.ExitCode = agents.Succeeded, "", nil

	ended, err := second.end(t.Context(), end)
	if ended || err != nil {
		t.Errorf("a later end: %v, %v", ended, err)
	}

	read(t, second, want)
}

// create records a launch and its task in one transaction, after one that rolls back.
func create(t *testing.T, srv server, task agents.Task) {
	t.Helper()

	var launch agents.LaunchRecord

	launch.ProjectID, launch.CreatedAt = task.ProjectID, task.CreatedAt
	launch.AgentID = task.AgentID
	launch.Launch.LaunchID, launch.Launch.Prompt = task.LaunchID, "go"

	both := func(ctx context.Context) error {
		err := srv.InsertLaunch(ctx, launch)
		if err != nil {
			return err
		}

		return srv.InsertTask(ctx, task)
	}

	err := srv.inTx(t.Context(), func(ctx context.Context) error {
		must(t, both(ctx))

		return errUndo
	})
	if !errors.Is(err, errUndo) {
		t.Fatal(err)
	}

	missing(t, srv, taskProject, taskID)
	must(t, srv.inTx(t.Context(), both))
}

// refused checks what leaves the open task as it was.
func refused(t *testing.T, srv server, task agents.Task, end agents.TaskEnd) {
	t.Helper()

	// Safety: a task is read only by its own ID, in its own project.
	missing(t, srv, taskProject, unknownTask)
	missing(t, srv, otherProject, taskID)

	if srv.InsertTask(t.Context(), task) == nil {
		t.Error("a task without the caller's transaction")
	}

	_, err := srv.EndTask(t.Context(), end)
	if err == nil {
		t.Error("an end without the caller's transaction")
	}

	err = srv.inTx(t.Context(), func(ctx context.Context) error {
		_, err := srv.EndTask(ctx, end)
		must(t, err)

		return errUndo
	})
	if !errors.Is(err, errUndo) {
		t.Fatal(err)
	}

	unknown, without := end, end
	unknown.LaunchID, without.Outcome = nextLaunch, ""

	ended, err := srv.end(t.Context(), unknown)
	if ended || err != nil {
		t.Errorf("an end by a launch without a task: %v, %v", ended, err)
	}

	_, err = srv.end(t.Context(), without)
	if err == nil {
		t.Error("an end without an outcome")
	}

	read(t, srv, task)
}

// race ends one task from two servers at once. One of the two calls ends it.
func race(t *testing.T, one, other server, end agents.TaskEnd) {
	t.Helper()

	results := make(chan bool, 2)

	var calls sync.WaitGroup

	for _, srv := range []server{one, other} {
		calls.Go(func() {
			ended, err := srv.end(t.Context(), end)
			if err != nil {
				t.Error(err)
			}

			results <- ended
		})
	}

	calls.Wait()

	if a, b := <-results, <-results; a == b {
		t.Errorf("two ends at once returned %v and %v", a, b)
	}
}

func read(t *testing.T, srv server, want agents.Task) {
	t.Helper()

	got, err := srv.GetTask(t.Context(), want.ProjectID, want.AgentID)
	must(t, err)

	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v, want %+v", got, want)
	}
}

func missing(t *testing.T, srv server, projectID, agentID string) {
	t.Helper()

	_, err := srv.GetTask(t.Context(), projectID, agentID)
	if !errors.Is(err, agents.ErrTaskNotFound) {
		t.Errorf("%s in %s: %v", agentID, projectID, err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
