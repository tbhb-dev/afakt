// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agent runs coding agents in workloads: it starts the launches that may start,
// runs them, and judges their results.
package agent

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

const idPrefix = "agent_launch"

const startLimit, readLimit = 5 * time.Second, 2 * time.Second

// SubmitLimit is the longest that [Service.Submit] waits.
const SubmitLimit = llmprofile.LoadLimit + startLimit

// Profiles looks up LLM profiles. A lookup can wait for a person.
type Profiles interface {
	Get(ctx context.Context, projectID string, key llmprofile.Lookup) (llmprofile.View, error)
}

// Launches starts launches, and reads what their workers reported.
type Launches interface {
	// Start can fail although the launch runs.
	Start(ctx context.Context, launch agent.Launch) error
	// Result waits until the launch or ctx ends. A launch that ended without a result, or
	// that has none yet, is one of the ErrLaunch errors.
	Result(ctx context.Context, launchID string) (agent.Result, error)
}

// Service has the agent launches of one project.
type Service struct {
	ProjectID string
	Profiles  Profiles
	Launches  Launches
}

// Submit gives the launch an ID, and starts it if its LLM profile is ready. It returns
// the ID as soon as the launch may run, so also with [agent.ErrLaunchUnacknowledged].
func (s Service) Submit(ctx context.Context, launch agent.Launch) (string, error) {
	launch.LaunchID = typeid.New(idPrefix, time.Now(), idbytes.New())
	launch.TimeLimitSeconds = cmp.Or(launch.TimeLimitSeconds, agent.DefaultTimeLimit)

	err := launch.Validate()
	if err != nil {
		return "", fmt.Errorf("submit: %w", err)
	}

	err = s.checkProfile(ctx, launch)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()

	err = s.Launches.Start(ctx, launch)
	if err != nil {
		return launch.LaunchID, fmt.Errorf("agent launch %s: %w: %w",
			launch.LaunchID, agent.ErrLaunchUnacknowledged, err)
	}

	return launch.LaunchID, nil
}

// Result says how a launch ended, and changes nothing. It waits at most two seconds, and
// returns [agent.ErrLaunchPending] if the launch still runs then.
func (s Service) Result(ctx context.Context, launchID string) (agent.Result, error) {
	parsed, err := typeid.Parse(idPrefix, launchID)
	if err != nil || parsed != launchID {
		return agent.Result{}, agent.ErrLaunchNotFound
	}

	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()

	result, err := s.Launches.Result(ctx, launchID)
	if err == nil && trusted(result, launchID) {
		return result, nil
	}

	outcome, reason := ending(err)
	if outcome == "" {
		return agent.Result{}, errors.Join(err)
	}

	var none agent.Result // Nobody knows the rest.

	none.LaunchID, none.Outcome, none.Reason = launchID, outcome, reason

	return none, nil
}

func (s Service) checkProfile(ctx context.Context, launch agent.Launch) error {
	ctx, cancel := context.WithTimeout(ctx, llmprofile.LoadLimit)
	defer cancel()

	ref, _ := llmprofile.ParseRef(launch.LLMProfile) // Already validated.

	view, err := s.Profiles.Get(ctx, s.ProjectID, llmprofile.Lookup{ID: "", Ref: ref})
	if err != nil {
		return fmt.Errorf("read launch profile: %w", err)
	}

	if !view.State.Ready() {
		return llmprofile.ErrNotReady
	}

	return nil
}

// trusted says whether a result is the launch's own, and claims success only after exit 0.
func trusted(result agent.Result, launchID string) bool {
	clean := result.ExitCode != nil && *result.ExitCode == 0 && result.Reason == ""
	ended := []agent.Outcome{agent.Failed, agent.TimedOut, agent.Lost}

	return result.LaunchID == launchID &&
		(result.Outcome == agent.Succeeded && clean || slices.Contains(ended, result.Outcome))
}

// ending says what the lack of a trusted result means. Only a launch that no worker took
// certainly left no workload behind. The outcome is empty if err doesn't tell the end.
func ending(err error) (agent.Outcome, string) {
	switch {
	case err == nil, errors.Is(err, agent.ErrLaunchUnreadable):
		return agent.Lost, "result-invalid-workload-may-still-run"
	case errors.Is(err, agent.ErrLaunchFailed):
		return agent.Lost, "execution-failed-workload-may-still-run"
	case errors.Is(err, agent.ErrLaunchSilent):
		return agent.Lost, "heartbeat-timeout-workload-may-still-run"
	case errors.Is(err, agent.ErrLaunchOverran):
		return agent.TimedOut, "execution-timeout-workload-may-still-run"
	case errors.Is(err, agent.ErrLaunchNotTaken):
		return agent.TimedOut, agent.NotTaken
	default:
		return "", ""
	}
}
