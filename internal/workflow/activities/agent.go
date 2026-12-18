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
	sessions map[string]*workload.Session
}

// QueueLaunch returns the durable receipt, even after cleanup.
func (a *Agents) QueueLaunch(ctx context.Context, requestID string) (execution.AgentLaunch, error) {
	var launch execution.AgentLaunch

	err := a.Store.WithOwnership(ctx, func(snapshot port.Ownership) error {
		var err error

		launch, err = queue(ctx, snapshot, requestID)

		return err
	})

	return launch, errors.Join(err)
}

func queue(
	ctx context.Context,
	snapshot port.Ownership,
	requestID string,
) (execution.AgentLaunch, error) {
	var launch execution.AgentLaunch

	for _, existing := range snapshot.Launches {
		if existing.RequestID == requestID {
			return existing, nil
		}
	}

	request, err := snapshot.Store.Request(ctx, requestID)
	if err != nil {
		return launch, fmt.Errorf("request: %w", err)
	}

	launch.RequestID, launch.Project, launch.Spec = requestID, request.Project, request.Spec

	if twin(snapshot, request.Spec.WorkKey) {
		launch.Phase, launch.Outcome, launch.Reason = execution.Ended, execution.Refused, execution.Twin

		return launch, nil
	}

	profile, err := snapshot.Store.Profile(ctx, request.Spec.Account)
	if err != nil {
		return launch, fmt.Errorf("profile: %w", err)
	}

	if profile.BlockedUntil.After(time.Now()) || profile.Project != request.Project {
		launch.Phase, launch.Outcome, launch.Reason = execution.Ended, execution.Refused, execution.AccountBlocked

		return launch, nil
	}

	launch, err = snapshot.Store.SaveLaunch(ctx, launch)
	if err != nil {
		return launch, fmt.Errorf("queue: %w", err)
	}

	return launch, nil
}

// PlaceLaunch reserves the single local slot until Cleanup.
func (a *Agents) PlaceLaunch(ctx context.Context, launchID string) (bool, error) {
	placed := false
	err := a.Store.WithOwnership(ctx, func(snapshot port.Ownership) error {
		launch, err := snapshot.Store.Launch(ctx, launchID)
		if err != nil || !available(snapshot, launchID) || launch.Phase == execution.Ended {
			return errors.Join(err)
		}

		if launch.Phase == execution.Queued {
			launch.Phase = execution.Placing
			_, err = snapshot.Store.SaveLaunch(ctx, launch)
		}

		placed = err == nil

		return errors.Join(err)
	})

	return placed && err == nil, errors.Join(err)
}

func link(
	ctx context.Context,
	snapshot port.Ownership,
	launchID string,
) (execution.AgentLaunch, error) {
	launch, err := snapshot.Store.Launch(ctx, launchID)
	if err != nil {
		return launch, errors.Join(err)
	}

	if !available(snapshot, launchID) ||
		(launch.Phase != execution.Placing && launch.Phase != execution.Provisioning) {
		return launch, errBusy
	}

	err = recoverLink(snapshot, &launch)
	if err != nil {
		return launch, err
	}

	if launch.WorkloadID == "" {
		var workload execution.Workload

		workload.Project = launch.Project
		workload.LaunchIDs = []string{launchID}
		workload.Workspace.Busy = true
		workload.Workspace.Repository = launch.Spec.Repository

		workload, err = snapshot.Store.SaveWorkload(ctx, workload)
		if err != nil {
			return launch, fmt.Errorf("workload: %w", err)
		}

		launch.WorkloadID = workload.ID
	}

	launch.Phase = execution.Provisioning
	launch, err = snapshot.Store.SaveLaunch(ctx, launch)

	return launch, errors.Join(err)
}

// ProvisionWorkload records both links before any guest can start.
func (a *Agents) ProvisionWorkload(
	ctx context.Context,
	launchID string,
) (execution.AgentLaunch, error) {
	var launch execution.AgentLaunch
	if a.VMProvider == nil {
		return launch, model.ErrUnsupported
	}

	err := a.Store.WithOwnership(ctx, func(snapshot port.Ownership) error {
		var err error

		launch, err = link(ctx, snapshot, launchID)

		return err
	})
	if err != nil {
		return launch, fmt.Errorf("link: %w", err)
	}

	session := a.session(launch.WorkloadID)
	if session != nil && session.Owner().LaunchID == launchID {
		record, err := a.Store.Workload(ctx, launch.WorkloadID)
		if err != nil || session.Owner() != owner(record) {
			return launch, errors.Join(errBusy, err)
		}

		return launch, nil
	}

	var spec model.WorkloadSpec

	spec.Labels = map[string]string{"afakt.workload": launch.WorkloadID}
	spec.ImageRef, spec.Resources, spec.Egress = launch.Spec.Image, launch.Spec.Resources, model.EgressDenied

	return launch, OpenWorkload(ctx, a, spec, launchID)
}

// OpenWorkload binds a newly provisioned or recovered supervisor to the embedded worker.
func OpenWorkload(
	ctx context.Context,
	agents *Agents,
	spec model.WorkloadSpec,
	expected string,
) error {
	workloadID := spec.Labels["afakt.workload"]

	err := agents.Store.WithOwnership(ctx, func(snapshot port.Ownership) error {
		return claim(ctx, snapshot, workloadID, expected, &spec)
	})
	if err != nil {
		return fmt.Errorf("claim: %w", err)
	}

	var limits workload.Limits

	session, err := workload.Create(
		ctx,
		agents.VMProvider,
		agents.Leases,
		workloadID,
		spec.Owner.Generation,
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

	if old := agents.sessions[workloadID]; old != nil &&
		old.Owner().Generation >= spec.Owner.Generation {
		return errBusy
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

	if launch.WorkloadID != "" {
		err = stop(a.session(launch.WorkloadID), launchID)
		if err != nil {
			return launch, err
		}
	}

	err = a.Store.WithOwnership(ctx, func(snapshot port.Ownership) error {
		launch, err = snapshot.Store.Launch(ctx, launchID)
		if err != nil || launch.Phase == execution.Ended {
			return errors.Join(err)
		}

		launch.Phase = execution.Stopping

		_, err = snapshot.Store.SaveLaunch(ctx, launch)
		if err != nil {
			return errors.Join(err)
		}

		err = a.idle(ctx, snapshot, launchID)
		if err != nil {
			return err
		}

		launch.Phase, launch.Outcome, launch.Reason = execution.Ended, outcome, reason
		_, err = snapshot.Store.SaveLaunch(ctx, launch)

		return errors.Join(err)
	})

	return launch, errors.Join(err)
}

var errBusy = errors.New("workload busy")

// ReleaseWorkload terminates an idle guest on explicit request.
func (a *Agents) ReleaseWorkload(ctx context.Context, workloadID string) error {
	workload, err := a.Store.Workload(ctx, workloadID)
	if err != nil {
		return fmt.Errorf("load workload: %w", err)
	}

	if workload.Released {
		return nil
	}

	if workload.Workspace.Busy {
		return errBusy
	}

	session := a.session(workloadID)
	if session == nil || session.Owner() != owner(workload) {
		return model.ErrStopped
	}

	workload.Releasing = true

	_, err = a.Store.SaveWorkload(ctx, workload)
	if err != nil {
		return fmt.Errorf("claim release: %w", err)
	}

	err = session.Terminate(ctx)
	if err != nil {
		return fmt.Errorf("terminate: %w", err)
	}

	workload.Released = true

	_, err = a.Store.SaveWorkload(ctx, workload)
	if err != nil {
		return fmt.Errorf("record release: %w", err)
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
