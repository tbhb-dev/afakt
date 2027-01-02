// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package app has the use cases of agent launches: it records and starts them, reads
// their results, and takes each through its workload to its result.
package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

var errSubmitKeyTaken = errors.New("submit key already taken")

const (
	idPrefix    = "agent_launch"
	agentPrefix = "agent"
)

const (
	startLimit = 5 * time.Second
	readLimit  = 2 * time.Second
	readPause  = 50 * time.Millisecond
)

// Store keeps the launches and their tasks.
type Store interface {
	// InTx runs work in one transaction, and keeps none of its writes after an error.
	InTx(ctx context.Context, work func(context.Context) error) error
	// InsertLaunch records a launch of a task, in the caller's transaction.
	InsertLaunch(ctx context.Context, record agents.LaunchRecord) error
	// InsertTask records a task with its first launch, in the transaction of that launch.
	InsertTask(ctx context.Context, task agents.Task) error
	// InsertSubmitKey records an idempotency key for a new task and its first launch, in the
	// caller's transaction. It returns false when an active row for the key already exists.
	InsertSubmitKey(ctx context.Context, replay agents.SubmitReplay) (bool, error)
	// GetSubmitKey returns the active replay record for project, caller, and key at now, or
	// [agents.ErrSubmitKeyNotFound].
	GetSubmitKey(
		ctx context.Context, projectID, caller, key string, now time.Time,
	) (agents.SubmitReplay, error)
	// EndTask ends the open task whose newest launch end names, in the caller's
	// transaction.
	EndTask(ctx context.Context, end agents.TaskEnd) (bool, error)
	// GetLaunch fails with [agents.ErrLaunchNotFound] without such a launch.
	GetLaunch(ctx context.Context, projectID, launchID string) (agents.LaunchRecord, error)
	// SetLaunchWorkload records the workload of a launch that hasn't ended.
	SetLaunchWorkload(ctx context.Context, launchID, workloadID, instanceID string) error
	// EndLaunch records the result of a launch. The first result stays. It says whether
	// this call was that one.
	EndLaunch(ctx context.Context, result agents.Result) (bool, error)
	// UnendedLaunches returns the IDs of the project's launches without a result.
	UnendedLaunches(ctx context.Context, projectID string) ([]string, error)
}

// Profiles looks up LLM profiles. A lookup can wait for a person.
type Profiles interface {
	Get(ctx context.Context, projectID string, key models.Lookup) (models.View, error)
}

// Workflows starts the workflows that follow launches.
type Workflows interface {
	// Start starts the workflow of a new launch. It refuses a second one.
	Start(ctx context.Context, launchID string) error
	// Ensure starts the workflow of a launch that has none running.
	Ensure(ctx context.Context, launchID string) error
}

// Records says in telemetry when each launch is accepted and when it ends.
type Records interface {
	// Accept calls the function that saves the launch with the trace context of its acceptance.
	Accept(ctx context.Context, record agents.LaunchRecord,
		save func(context.Context, string) error) error
	// End records the result of an ended launch, once. refusal is the code of a refused
	// workload, and empty otherwise.
	End(ctx context.Context, record agents.LaunchRecord, refusal string)
}

// Service has the agent launches of one project.
type Service struct {
	ProjectID string
	Store     Store
	Profiles  Profiles
	Workflows Workflows
	Patches   Patches
	Records   Records
}

// Submit gives the launch an ID, and records its task and starts it if its LLM profile is
// ready. With a non-empty key, a repeated request returns the original IDs without starting
// a second launch, and a different request under the same key fails with
// [agents.ErrIdempotencyConflict]. It returns the IDs as soon as both are recorded, so also
// with [agents.ErrLaunchUnacknowledged]: a later [Service.Sweep] starts that one.
func (s Service) Submit(
	ctx context.Context, launch agents.Launch, key agents.SubmitKey,
) (agents.Submitted, error) {
	var none agents.Submitted

	now := time.Now()
	launch.LaunchID = typeid.New(idPrefix, now, idbytes.New())
	launch.TimeLimitSeconds = cmp.Or(launch.TimeLimitSeconds, agents.DefaultTimeLimit)

	err := errors.Join(key.Validate(), launch.Validate())
	if err != nil {
		return none, fmt.Errorf("submit: %w", err)
	}

	digest, ids, replayed, err := s.checkReplay(ctx, launch, key, now)
	if err != nil || replayed {
		return ids, err
	}

	err = s.checkProfile(ctx, launch)
	if err != nil {
		return none, err
	}

	ids = agents.Submitted{
		AgentID: typeid.New(agentPrefix, now, idbytes.New()), LaunchID: launch.LaunchID,
	}
	record := agents.LaunchRecord{
		ProjectID: s.ProjectID, AgentID: ids.AgentID, Launch: launch, CreatedAt: now,
		WorkloadID: "", InstanceID: "", TraceParent: "",
		Result: agents.Result{
			LaunchID: launch.LaunchID, Worker: "", WorkloadID: "", Outcome: "", ExitCode: nil,
			Stdout: "", Stderr: "", Reason: "",
		},
	}

	err = s.Records.Accept(ctx, record, func(ctx context.Context, traceParent string) error {
		record.TraceParent = traceParent

		return s.record(ctx, record, key, digest)
	})
	if errors.Is(err, errSubmitKeyTaken) {
		return s.replay(ctx, key, digest, now)
	}

	if err != nil {
		return none, fmt.Errorf("record the launch: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()

	err = s.Workflows.Start(ctx, launch.LaunchID)
	if err != nil {
		return ids, fmt.Errorf("agent launch %s: %w: %w",
			launch.LaunchID, agents.ErrLaunchUnacknowledged, err)
	}

	return ids, nil
}

// Result says how a launch ended, and changes nothing. It waits at most two seconds, and
// returns [agents.ErrLaunchPending] if the launch still runs then.
func (s Service) Result(ctx context.Context, launchID string) (agents.Result, error) {
	var none agents.Result

	wait, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()

	for {
		record, err := s.launch(ctx, launchID)
		if err != nil {
			return none, err
		}

		if record.Ended() {
			return record.Result, nil
		}

		select {
		case <-wait.Done():
			return none, stillWaiting(ctx)
		case <-time.After(readPause):
		}
	}
}

// stillWaiting is why a wait ended without a result: the caller left, or the launch
// still runs.
func stillWaiting(ctx context.Context) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("wait for the result: %w", err)
	}

	return agents.ErrLaunchPending
}

// Sweep starts a workflow for each launch that has no result and no workflow that runs,
// such as one that the server recorded just before it stopped. A launch whose workflow
// it can't start waits for the next sweep, and the others go on.
func (s Service) Sweep(ctx context.Context) error {
	launches, err := s.Store.UnendedLaunches(ctx, s.ProjectID)
	if err != nil {
		return fmt.Errorf("list the launches without a result: %w", err)
	}

	var failed []error

	for _, launchID := range launches {
		limited, cancel := context.WithTimeout(ctx, startLimit)
		failed = append(failed, s.Workflows.Ensure(limited, launchID))

		cancel()
	}

	return errors.Join(failed...)
}

// record keeps a new task, its first launch, and any submit key, all or none.
func (s Service) record(
	ctx context.Context, record agents.LaunchRecord, key agents.SubmitKey, digest string,
) error {
	var task agents.Task

	task.AgentID, task.ProjectID = record.AgentID, record.ProjectID
	task.LaunchID, task.CreatedAt = record.Launch.LaunchID, record.CreatedAt

	err := s.Store.InTx(ctx, func(ctx context.Context) error {
		err := s.Store.InsertLaunch(ctx, record)
		if err != nil {
			return fmt.Errorf("record the first launch: %w", err)
		}

		err = s.Store.InsertTask(ctx, task)
		if err != nil || key.Key == "" {
			return err
		}

		inserted, err := s.Store.InsertSubmitKey(ctx, agents.SubmitReplay{
			ProjectID: s.ProjectID, Caller: key.Caller, Key: key.Key, RequestDigest: digest,
			Submitted: agents.Submitted{AgentID: record.AgentID, LaunchID: record.Launch.LaunchID},
			CreatedAt: record.CreatedAt, ExpiresAt: record.CreatedAt.Add(agents.SubmitKeyRetention),
		})
		if err == nil && !inserted {
			return errSubmitKeyTaken
		}

		return err
	})
	if err != nil {
		return fmt.Errorf("record the task: %w", err)
	}

	return nil
}

func (s Service) checkReplay(
	ctx context.Context, launch agents.Launch, key agents.SubmitKey, now time.Time,
) (string, agents.Submitted, bool, error) {
	var none agents.Submitted

	if key.Key == "" {
		return "", none, false, nil
	}

	canonical, err := json.Marshal(launch)
	if err != nil {
		return "", none, false, fmt.Errorf("digest launch: %w", err)
	}

	digest := fmt.Sprintf("%x", sha256.Sum256(canonical))
	ids, err := s.replay(ctx, key, digest, now)

	if errors.Is(err, agents.ErrSubmitKeyNotFound) {
		return digest, none, false, nil
	}

	return digest, ids, err == nil, err
}

func (s Service) replay(
	ctx context.Context, key agents.SubmitKey, digest string, now time.Time,
) (agents.Submitted, error) {
	var none agents.Submitted

	saved, err := s.Store.GetSubmitKey(ctx, s.ProjectID, key.Caller, key.Key, now)
	if err != nil {
		return none, fmt.Errorf("read submit key: %w", err)
	}

	if saved.RequestDigest != digest {
		return none, agents.ErrIdempotencyConflict
	}

	return saved.Submitted, nil
}

// launch reads a launch of the project by its full ID.
func (s Service) launch(ctx context.Context, launchID string) (agents.LaunchRecord, error) {
	var none agents.LaunchRecord

	parsed, err := typeid.Parse(idPrefix, launchID)
	if err != nil || parsed != launchID {
		return none, agents.ErrLaunchNotFound
	}

	record, err := s.Store.GetLaunch(ctx, s.ProjectID, launchID)
	if err != nil {
		return none, fmt.Errorf("read the launch: %w", err)
	}

	return record, nil
}

func (s Service) checkProfile(ctx context.Context, launch agents.Launch) error {
	ctx, cancel := context.WithTimeout(ctx, models.LoadLimit)
	defer cancel()

	ref, _ := models.ParseRef(launch.LLMProfile) // Already validated.

	view, err := s.Profiles.Get(ctx, s.ProjectID, models.Lookup{ID: "", Ref: ref})
	if err != nil {
		return fmt.Errorf("read launch profile: %w", err)
	}

	if !view.State.Ready() {
		return models.ErrNotReady
	}

	return nil
}
