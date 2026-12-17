// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"go.temporal.io/sdk/activity"

	"go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/port"
	model "go.tbhb.dev/afakt/internal/domain/workload"
)

// GuestCommands supplies trusted guest commands for a resolved launch spec.
type GuestCommands interface {
	Prepare(spec execution.LaunchSpec) model.Command
	Harness(spec execution.LaunchSpec) model.Command
	Collect(spec execution.LaunchSpec) model.Command
}

// Agents owns admission and the live sessions of one embedded worker.
type Agents struct {
	Store      port.AgentStore
	VMProvider port.VMProvider
	Leases     port.LeaseStore
	Commands   GuestCommands

	mu       sync.Mutex
	keys     map[string]string
	requests map[string]string
	slot     string
	sessions map[string]*workload.Session
}

// QueueLaunch checks the resolved credential profile and claims the work key atomically.
func (a *Agents) QueueLaunch(ctx context.Context, requestID string) (execution.AgentLaunch, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	var launch execution.AgentLaunch

	if a.keys == nil {
		a.keys = make(map[string]string)
		a.requests = make(map[string]string)
	}

	if existing := a.requests[requestID]; existing != "" {
		return a.load(ctx, existing)
	}

	request, err := a.Store.Request(ctx, requestID)
	if err != nil {
		return launch, fmt.Errorf("request: %w", err)
	}

	launch.RequestID, launch.Project, launch.Spec = requestID, request.Project, request.Spec

	key := request.Spec.WorkKey
	if a.keys[key] != "" {
		launch.Phase, launch.Outcome, launch.Reason = execution.Ended, execution.Refused, execution.Twin

		return launch, nil
	}

	profile, err := a.Store.Profile(ctx, request.Spec.Account)
	if err != nil {
		return launch, fmt.Errorf("profile: %w", err)
	}

	if profile.BlockedUntil.After(time.Now()) || profile.Project != request.Project {
		launch.Phase, launch.Outcome, launch.Reason = execution.Ended, execution.Refused, execution.AccountBlocked

		return launch, nil
	}

	launch, err = a.Store.SaveLaunch(ctx, launch)
	if err != nil {
		return launch, fmt.Errorf("queue: %w", err)
	}

	a.requests[requestID] = launch.ID
	if key != "" {
		a.keys[key] = launch.ID
	}

	return launch, nil
}

// PlaceLaunch reserves the single local slot until Cleanup.
func (a *Agents) PlaceLaunch(ctx context.Context, launchID string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.slot != "" {
		return a.slot == launchID, nil
	}

	launch, err := a.load(ctx, launchID)
	if err != nil {
		return false, err
	}

	err = a.save(ctx, launch, execution.Placing)
	if err != nil {
		return false, err
	}

	a.slot = launchID

	return true, nil
}

// ProvisionWorkload creates a lease without expiry, retaining it across launches.
func (a *Agents) ProvisionWorkload(
	ctx context.Context,
	launchID string,
) (execution.AgentLaunch, error) {
	launch, err := a.load(ctx, launchID)
	if err != nil {
		return launch, err
	}

	if a.VMProvider == nil {
		return launch, model.ErrUnsupported
	}

	if launch.WorkloadID == "" {
		var workload execution.Workload

		workload.Project = launch.Project
		workload.LaunchIDs = []string{launchID}
		workload.Workspace.Busy = true
		workload.Workspace.Repository = launch.Spec.Repository

		workload, err = a.Store.SaveWorkload(ctx, workload)
		if err != nil {
			return launch, fmt.Errorf("workload: %w", err)
		}

		launch.WorkloadID = workload.ID

		err = a.save(ctx, launch, execution.Provisioning)
		if err != nil {
			return launch, err
		}
	}

	if a.session(launch.WorkloadID) != nil {
		return launch, nil
	}

	var spec model.WorkloadSpec

	spec.Labels = map[string]string{"afakt.workload": launch.WorkloadID}
	spec.ImageRef, spec.Resources, spec.Egress = launch.Spec.Image, launch.Spec.Resources, model.EgressDenied

	return launch, OpenWorkload(ctx, a, spec)
}

// OpenWorkload binds a newly provisioned or recovered supervisor to the embedded worker.
func OpenWorkload(ctx context.Context, agents *Agents, spec model.WorkloadSpec) error {
	workloadID := spec.Labels["afakt.workload"]

	var limits workload.Limits

	session, err := workload.Create(
		ctx,
		agents.VMProvider,
		agents.Leases,
		workloadID,
		1,
		spec,
		limits,
	)
	if err != nil {
		return fmt.Errorf("boot workload: %w", err)
	}

	agents.mu.Lock()
	defer agents.mu.Unlock()

	if agents.sessions == nil {
		agents.sessions = make(map[string]*workload.Session)
	}

	agents.sessions[workloadID] = session

	return nil
}

// PrepareWorkspace runs the workspace setup inside the guest.
func (a *Agents) PrepareWorkspace(ctx context.Context, launchID string) error {
	launch, err := a.load(ctx, launchID)
	if err != nil {
		return err
	}

	return execute(ctx, a.session(launch.WorkloadID), a.Commands.Prepare(launch.Spec))
}

func execute(ctx context.Context, session *workload.Session, cmd model.Command) error {
	if session == nil {
		return model.ErrStopped
	}

	exit, err := session.Exec(ctx, cmd, nil, io.Discard, io.Discard)
	if err != nil {
		return fmt.Errorf("guest exec: %w", err)
	}

	if exit.Code != 0 {
		return errCommand
	}

	return nil
}

var errCommand = errors.New("guest command failed")

type progress struct{ offset atomic.Int64 }

func (p *progress) Write(data []byte) (int, error) {
	p.offset.Add(int64(len(data)))

	return len(data), nil
}

func (p *progress) heartbeat(ctx context.Context) {
	const interval = 10 * time.Second

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			activity.RecordHeartbeat(ctx, execution.Running, p.offset.Load(), 1)
		}
	}
}

// RunHarness streams output until exit. Kill can signal the exec independently.
func (a *Agents) RunHarness(ctx context.Context, launchID string) (int, error) {
	launch, err := a.load(ctx, launchID)
	if err != nil {
		return 0, err
	}

	session := a.session(launch.WorkloadID)

	if session == nil {
		return 0, model.ErrStopped
	}

	var output progress

	stream, err := session.Start(
		context.WithoutCancel(ctx),
		launchID,
		a.Commands.Harness(launch.Spec),
		&output,
		&output,
	)
	if err != nil {
		return 0, fmt.Errorf("start harness: %w", err)
	}

	_ = stream.Input.Close()

	err = a.save(ctx, launch, execution.Running)
	if err != nil {
		_ = session.Signal(launchID, model.Kill)

		return 0, err
	}

	child, cancel := context.WithCancel(ctx)
	defer cancel()

	go output.heartbeat(child)

	exit, err := stream.Wait()
	if err != nil {
		return 0, fmt.Errorf("wait for harness: %w", err)
	}

	return exit.Code, nil
}

// Kill stops only this launch, leaving the guest intact.
func (a *Agents) Kill(ctx context.Context, launchID string) error {
	launch, err := a.load(ctx, launchID)
	if err != nil {
		return err
	}

	return stop(a.session(launch.WorkloadID), launchID)
}

func stop(session *workload.Session, launchID string) error {
	if session == nil {
		return nil
	}

	err := session.Signal(launchID, model.Kill)
	if err != nil && !errors.Is(err, model.ErrStopped) {
		return fmt.Errorf("kill harness: %w", err)
	}

	return nil
}

// Collect runs after a harness exits, including on cancellation.
func (a *Agents) Collect(ctx context.Context, launchID string) error {
	launch, err := a.load(ctx, launchID)
	if err != nil {
		return err
	}

	session := a.session(launch.WorkloadID)
	if session == nil {
		return nil
	}

	err = a.save(ctx, launch, execution.Stopping)
	if err != nil {
		return err
	}

	return execute(ctx, session, a.Commands.Collect(launch.Spec))
}

// Cleanup records the result and frees both reservations without terminating the guest.
func (a *Agents) Cleanup(
	ctx context.Context,
	launchID string,
	outcome execution.Outcome,
	reason execution.Reason,
) (execution.AgentLaunch, error) {
	launch, err := a.load(ctx, launchID)
	if err != nil {
		return launch, err
	}

	if launch.Phase == execution.Ended {
		return launch, nil
	}
	defer a.free(launch)

	err = a.save(ctx, launch, execution.Stopping)
	if err != nil {
		return launch, err
	}

	if launch.WorkloadID != "" {
		err = a.idle(ctx, launch)
		if err != nil {
			return launch, err
		}
	}

	launch.Phase, launch.Outcome, launch.Reason = execution.Ended, outcome, reason

	return launch, a.save(ctx, launch, execution.Ended)
}

var errBusy = errors.New("workload busy")

// ReleaseWorkload terminates an idle guest on explicit request.
func (a *Agents) ReleaseWorkload(ctx context.Context, workloadID string) error {
	workload, err := a.Store.Workload(ctx, workloadID)
	if err != nil {
		return fmt.Errorf("load workload: %w", err)
	}

	if workload.Workspace.Busy {
		return errBusy
	}

	session := a.session(workloadID)
	if session == nil {
		return nil
	}

	err = session.Terminate(ctx)
	if err != nil {
		return fmt.Errorf("terminate: %w", err)
	}

	a.mu.Lock()
	delete(a.sessions, workloadID)
	a.mu.Unlock()

	return nil
}

func (a *Agents) load(ctx context.Context, launchID string) (execution.AgentLaunch, error) {
	launch, err := a.Store.Launch(ctx, launchID)
	if err != nil {
		return launch, fmt.Errorf("launch: %w", err)
	}

	return launch, nil
}

func (a *Agents) save(
	ctx context.Context,
	launch execution.AgentLaunch,
	phase execution.Phase,
) error {
	launch.Phase = phase

	_, err := a.Store.SaveLaunch(ctx, launch)
	if err != nil {
		return fmt.Errorf("record phase %s: %w", phase, err)
	}

	return nil
}

func (a *Agents) session(workloadID string) *workload.Session {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.sessions[workloadID]
}

func (a *Agents) idle(ctx context.Context, launch execution.AgentLaunch) error {
	err := stop(a.session(launch.WorkloadID), launch.ID)
	if err != nil {
		return err
	}

	workload, err := a.Store.Workload(ctx, launch.WorkloadID)
	if err != nil {
		return fmt.Errorf("load workload: %w", err)
	}

	workload.Workspace.Busy = false

	_, err = a.Store.SaveWorkload(ctx, workload)
	if err != nil {
		return fmt.Errorf("idle workload: %w", err)
	}

	return nil
}

func (a *Agents) free(launch execution.AgentLaunch) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.slot == launch.ID {
		a.slot = ""
	}

	if a.keys[launch.Spec.WorkKey] == launch.ID {
		delete(a.keys, launch.Spec.WorkKey)
	}

	delete(a.requests, launch.RequestID)
}
