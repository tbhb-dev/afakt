// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package app has the use cases of agent launches: it records and starts them, reads
// their results, and takes each through its workload to its result.
package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const idPrefix = "agent_launch"

const (
	startLimit = 5 * time.Second
	readLimit  = 2 * time.Second
	readPause  = 50 * time.Millisecond
)

// Store keeps the launches.
type Store interface {
	InsertLaunch(ctx context.Context, record agents.LaunchRecord) error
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

// Service has the agent launches of one project.
type Service struct {
	ProjectID string
	Store     Store
	Profiles  Profiles
	Workflows Workflows
	Records   *telemetry.AgentLaunches
}

// Submit gives the launch an ID, and records and starts it if its LLM profile is ready.
// It returns the ID as soon as the launch is recorded, so also with
// [agents.ErrLaunchUnacknowledged]: a later [Service.Sweep] starts that one.
func (s Service) Submit(ctx context.Context, launch agents.Launch) (string, error) {
	now := time.Now()
	launch.LaunchID = typeid.New(idPrefix, now, idbytes.New())
	launch.TimeLimitSeconds = cmp.Or(launch.TimeLimitSeconds, agents.DefaultTimeLimit)

	err := launch.Validate()
	if err != nil {
		return "", fmt.Errorf("submit: %w", err)
	}

	err = s.checkProfile(ctx, launch)
	if err != nil {
		return "", err
	}

	record := agents.LaunchRecord{
		ProjectID: s.ProjectID, Launch: launch, CreatedAt: now, WorkloadID: "", InstanceID: "",
		TraceParent: "",
		Result: agents.Result{
			LaunchID: launch.LaunchID, Worker: "", WorkloadID: "", Outcome: "", ExitCode: nil,
			Stdout: "", Stderr: "", Reason: "",
		},
	}

	err = s.Records.Accept(ctx, described(launch),
		func(ctx context.Context, traceParent string) error {
			record.TraceParent = traceParent

			return s.Store.InsertLaunch(ctx, record)
		})
	if err != nil {
		return "", fmt.Errorf("record the launch: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()

	err = s.Workflows.Start(ctx, launch.LaunchID)
	if err != nil {
		return launch.LaunchID, fmt.Errorf("agent launch %s: %w: %w",
			launch.LaunchID, agents.ErrLaunchUnacknowledged, err)
	}

	return launch.LaunchID, nil
}

// described is what the records of a launch may say of its request.
func described(launch agents.Launch) telemetry.AgentLaunch {
	var repository string
	if launch.Workspace != nil && launch.Workspace.Git != nil {
		// A checked address has https, and no user, password, query, or fragment.
		repository = strings.TrimPrefix(launch.Workspace.Git.Repository, "https://")
	}

	return telemetry.AgentLaunch{
		ID: launch.LaunchID, Harness: launch.Harness, Model: launch.Model, Effort: launch.Effort,
		Repository: repository, WorkloadID: "", Worker: "", Outcome: "", ExitCode: nil,
	}
}

// Result says how a launch ended, and changes nothing. It waits at most two seconds, and
// returns [agents.ErrLaunchPending] if the launch still runs then.
func (s Service) Result(ctx context.Context, launchID string) (agents.Result, error) {
	var none agents.Result

	parsed, err := typeid.Parse(idPrefix, launchID)
	if err != nil || parsed != launchID {
		return none, agents.ErrLaunchNotFound
	}

	wait, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()

	for {
		record, err := s.Store.GetLaunch(ctx, s.ProjectID, launchID)
		if err != nil {
			return none, fmt.Errorf("read the launch: %w", err)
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
