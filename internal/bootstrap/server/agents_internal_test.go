// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

type guestFixture struct{ released atomic.Int32 }

func (g *guestFixture) RecordLease(
	_ context.Context,
	_ workload.Lease,
	action workload.Action,
) error {
	if action == workload.Release {
		g.released.Add(1)
	}

	return nil
}

func (*guestFixture) Prepare(_ execution.LaunchSpec) workload.Command { return command("true") }
func (*guestFixture) Collect(_ execution.LaunchSpec) workload.Command { return command("true") }
func (*guestFixture) Harness(spec execution.LaunchSpec) workload.Command {
	if spec.Harness == "slow" {
		return command("sleep", "60")
	}

	return command("echo", "done")
}

func command(args ...string) workload.Command {
	var cmd workload.Command

	cmd.Args = args

	return cmd
}

type fixture struct {
	store   sqlite.Store
	api     AgentClient
	account string
}

func TestAgents(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	store, err := sqlite.Open(ctx, ":memory:")
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	var addresses config.Addresses

	srv, err := startTemporal(ctx, addresses)
	requireOK(t, err)

	defer srv.stop()

	guest := new(guestFixture)
	stop, err := registerAgents(
		srv.conn,
		&activities.Agents{
			Workloads: &activities.Workloads{
				Store:      store,
				VMProvider: vmprovidertest.NewProcessVMProvider(),
				Leases:     guest,
			},
			Commands: guest,
		},
	)

	requireOK(t, err)

	defer stop()

	var profile llm.CredentialProfile

	profile, err = store.SaveProfile(ctx, profile)
	requireOK(t, err)

	runs := fixture{
		store:   store,
		api:     AgentClient{Temporal: srv.conn},
		account: profile.ID,
	}
	runs.cancel(ctx, t, guest)
	runs.success(ctx, t)

	profile.BlockedUntil = time.Now().Add(time.Hour)
	_, err = store.SaveProfile(ctx, profile)
	requireOK(t, err)

	blocked := runs.result(ctx, t, runs.start(ctx, t, "fast", "key"))
	if blocked.Outcome != execution.Refused || blocked.Reason != execution.AccountBlocked {
		t.Fatal(blocked)
	}

	if guest.released.Load() != 2 {
		t.Fatal("expected two explicit releases")
	}
}

func (f fixture) cancel(ctx context.Context, t *testing.T, guest *guestFixture) {
	t.Helper()
	request := f.start(ctx, t, "slow", "key")
	running := f.running(ctx, t, request)

	twin := f.result(ctx, t, f.start(ctx, t, "fast", "key"))
	if twin.Outcome != execution.Refused || twin.Reason != execution.Twin {
		t.Fatal(twin)
	}

	full := f.result(ctx, t, f.start(ctx, t, "fast", "other"))
	if full.Reason != execution.NoCapacity {
		t.Fatal(full)
	}

	requireOK(t, f.api.Kill(ctx, running.ID))

	killed := f.result(ctx, t, request)
	if killed.Outcome != execution.Cancelled || killed.Reason != execution.Killed {
		t.Fatal(killed)
	}

	workload, err := f.store.Workload(ctx, killed.WorkloadID)
	requireOK(t, err)

	if workload.Workspace.Busy || guest.released.Load() != 0 {
		t.Fatal("cleanup must leave an idle guest")
	}

	f.release(ctx, t, killed.WorkloadID)
}

func (f fixture) success(ctx context.Context, t *testing.T) {
	t.Helper()
	request := f.start(ctx, t, "fast", "key")

	launch := f.result(ctx, t, request)
	if launch.Outcome != execution.Succeeded {
		t.Fatal(launch)
	}

	f.phases(ctx, t, launch)
	f.release(ctx, t, launch.WorkloadID)
}

func (f fixture) start(ctx context.Context, t *testing.T, harness, key string) string {
	t.Helper()

	var req execution.LaunchRequest

	req.Spec.Account, req.Spec.Harness, req.Spec.WorkKey = f.account, harness, key
	req.Spec.QueueTimeout = 100 * time.Millisecond
	req, err := f.store.SaveRequest(ctx, req)
	requireOK(t, err)
	requireOK(t, f.api.Dispatch(ctx, req.ID))

	return req.ID
}

func (f fixture) result(ctx context.Context, t *testing.T, request string) execution.AgentLaunch {
	t.Helper()

	var launch execution.AgentLaunch
	requireOK(
		t,
		f.api.Temporal.GetWorkflow(ctx, "agent-launch-request/"+request, "").Get(ctx, &launch),
	)

	return launch
}

func (f fixture) release(ctx context.Context, t *testing.T, workload string) {
	t.Helper()
	requireOK(t, f.api.Release(ctx, workload))
	requireOK(t, f.api.Temporal.GetWorkflow(ctx, "workload/"+workload+"/release", "").Get(ctx, nil))
}

func (f fixture) running(ctx context.Context, t *testing.T, request string) execution.AgentLaunch {
	t.Helper()

	var seq int64

	for {
		requireOK(t, ctx.Err())

		change, err := f.store.Outbox(ctx, seq)
		if err != nil {
			time.Sleep(10 * time.Millisecond)

			continue
		}

		seq = change.Seq

		if change.Kind != "al" {
			continue
		}

		launch, err := f.store.Launch(ctx, change.RecordID)
		requireOK(t, err)

		if launch.RequestID == request && launch.Phase == execution.Running {
			return launch
		}
	}
}

func (f fixture) phases(ctx context.Context, t *testing.T, launch execution.AgentLaunch) {
	t.Helper()

	var (
		phases []execution.Phase
		seq    int64
	)
	for {
		change, err := f.store.Outbox(ctx, seq)
		requireOK(t, err)

		seq = change.Seq
		if change.RecordID != launch.ID {
			continue
		}

		var saved struct {
			Phase execution.Phase `json:"phase"`
		}
		requireOK(t, json.Unmarshal([]byte(change.Body), &saved))

		phases = append(phases, saved.Phase)
		if saved.Phase == execution.Ended {
			break
		}
	}

	if !slices.Equal(
		phases,
		[]execution.Phase{"queued", "placing", "provisioning", "running", "stopping", "ended"},
	) {
		t.Fatal(phases)
	}
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestAgentReplay(t *testing.T) {
	t.Parallel()

	replayer := worker.NewWorkflowReplayer()
	replayer.RegisterWorkflow(workflow.AgentDispatcher)
	replayer.RegisterWorkflow(workflow.AgentLauncher)
	replayer.RegisterWorkflow(workflow.WorkloadRelease)
	replayer.RegisterWorkflow(workflow.WorkloadCreate)

	for _, name := range []string{"dispatcher", "launcher", "release", "create", "create-failed"} {
		requireOK(t, replayer.ReplayWorkflowHistoryFromJSONFile(nil, "testdata/"+name+".json"))
	}
}
