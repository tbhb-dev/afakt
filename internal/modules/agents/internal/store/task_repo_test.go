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

	inTx  func(context.Context, func(context.Context) error) error
	close func() error
}

func startServer(t *testing.T, open opener, address string) server {
	t.Helper()

	opened, err := open(t.Context(), address, store.Migrations())
	must(t, err)

	handle := opened.For("agents")

	return server{Store: store.New(handle), inTx: handle.InTx, close: opened.Close}
}

// tasks checks the store of tasks on one empty database.
func tasks(t *testing.T, open opener, address string) {
	t.Helper()

	first := startServer(t, open, address)
	want := agents.Task{
		AgentID: taskID, ProjectID: taskProject, LaunchID: taskLaunch,
		State: agents.TaskQueued, CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 6000, time.UTC),
		Outcome: "", Reason: "", ExitCode: nil, EndedAt: time.Time{},
	}
	end := agents.TaskEnd{
		AgentID: taskID, Outcome: agents.Failed, Reason: "harness-failed", ExitCode: new(3),
	}

	create(t, first, want)
	read(t, first, want)
	refused(t, first, want, end)

	// An end that the caller rolls back leaves the task open.
	err := first.inTx(t.Context(), func(ctx context.Context) error {
		ends(ctx, t, first, end, true)

		return errUndo
	})
	if !errors.Is(err, errUndo) {
		t.Fatal(err)
	}

	read(t, first, want)
	race(t, first, startServer(t, open, address), end)

	got, err := first.GetTask(t.Context(), taskProject, taskID)
	must(t, err)

	if got.EndedAt.IsZero() {
		t.Error("an ended task without its time")
	}

	want.State, want.EndedAt = agents.TaskEnded, got.EndedAt
	want.Outcome, want.Reason, want.ExitCode = end.Outcome, end.Reason, end.ExitCode
	read(t, first, want)
	must(t, first.close())

	// After a restart, the record reads the same, and a later end changes nothing.
	second := startServer(t, open, address)
	t.Cleanup(func() { must(t, second.close()) })

	read(t, second, want)
	must(t, second.inTx(t.Context(), func(ctx context.Context) error {
		late := agents.TaskEnd{AgentID: taskID, Outcome: agents.Succeeded, Reason: "", ExitCode: nil}
		ends(ctx, t, second, late, false)

		return nil
	}))
	read(t, second, want)
}

// create records a launch and its task in one transaction, after one that rolls back.
func create(t *testing.T, on server, task agents.Task) {
	t.Helper()

	both := func(ctx context.Context) error {
		err := on.InsertLaunch(ctx, agents.LaunchRecord{
			ProjectID: task.ProjectID, CreatedAt: task.CreatedAt, WorkloadID: "", InstanceID: "",
			Launch: agents.Launch{
				LaunchID: task.LaunchID, Harness: agents.Claude, LLMProfile: "claude-code:primary",
				ImageDigest: "", Prompt: "go", TimeLimitSeconds: agents.MinTimeLimit,
			},
			Result: agents.Result{
				LaunchID: "", Worker: "", WorkloadID: "", Outcome: "", ExitCode: nil,
				Stdout: "", Stderr: "", Reason: "",
			},
		})
		if err != nil {
			return err
		}

		return on.InsertTask(ctx, task)
	}

	err := on.inTx(t.Context(), func(ctx context.Context) error {
		must(t, both(ctx))

		return errUndo
	})
	if !errors.Is(err, errUndo) {
		t.Fatal(err)
	}

	missing(t, on, taskProject, taskID)
	must(t, on.inTx(t.Context(), both))
}

// refused checks what leaves the open task as it was.
func refused(t *testing.T, on server, task agents.Task, end agents.TaskEnd) {
	t.Helper()

	// Safety: a task is read only by its own ID, in its own project.
	missing(t, on, taskProject, unknownTask)
	missing(t, on, otherProject, taskID)

	if on.InsertTask(t.Context(), task) == nil {
		t.Error("a task without the caller's transaction")
	}

	_, err := on.EndTask(t.Context(), end)
	if err == nil {
		t.Error("an end without the caller's transaction")
	}

	unknown, without := end, end
	unknown.AgentID, without.Outcome = unknownTask, ""

	for name, wrong := range map[string]agents.TaskEnd{
		"an unknown task": unknown, "no outcome": without,
	} {
		err := on.inTx(t.Context(), func(ctx context.Context) error {
			_, err := on.EndTask(ctx, wrong)

			return err
		})
		if err == nil || (wrong.Outcome != "" && !errors.Is(err, agents.ErrTaskNotFound)) {
			t.Errorf("%s: %v", name, err)
		}
	}

	read(t, on, task)
}

// race ends one task from two servers at once. One of the two calls ends it.
func race(t *testing.T, one, other server, end agents.TaskEnd) {
	t.Helper()

	defer func() { must(t, other.close()) }()

	results := make(chan bool, 2)

	var calls sync.WaitGroup

	for _, on := range []server{one, other} {
		calls.Go(func() {
			err := on.inTx(t.Context(), func(ctx context.Context) error {
				ended, err := on.EndTask(ctx, end)
				results <- ended

				return err
			})
			if err != nil {
				t.Error(err)
			}
		})
	}

	calls.Wait()

	if a, b := <-results, <-results; a == b {
		t.Errorf("two ends at once returned %v and %v", a, b)
	}
}

func ends(
	ctx context.Context, t *testing.T, on server, end agents.TaskEnd, want bool,
) {
	t.Helper()

	ended, err := on.EndTask(ctx, end)
	must(t, err)

	if ended != want {
		t.Errorf("ended %v, want %v", ended, want)
	}
}

func read(t *testing.T, on server, want agents.Task) {
	t.Helper()

	got, err := on.GetTask(t.Context(), want.ProjectID, want.AgentID)
	must(t, err)

	if !got.CreatedAt.Equal(want.CreatedAt) || !got.EndedAt.Equal(want.EndedAt) {
		t.Errorf("times %v and %v, want %v and %v",
			got.CreatedAt, got.EndedAt, want.CreatedAt, want.EndedAt)
	}

	got.CreatedAt, got.EndedAt = want.CreatedAt, want.EndedAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v, want %+v", got, want)
	}
}

func missing(t *testing.T, on server, projectID, agentID string) {
	t.Helper()

	_, err := on.GetTask(t.Context(), projectID, agentID)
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
