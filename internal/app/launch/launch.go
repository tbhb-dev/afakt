// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package launch decides whether an agent launch may start, and starts it.
package launch

import (
	"context"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

const startLimit = 5 * time.Second

// SubmitLimit is the longest that [Service.Submit] waits.
const SubmitLimit = llmprofile.LoadLimit + startLimit

// Profiles looks up LLM profiles. A lookup can wait for a person.
type Profiles interface {
	Get(ctx context.Context, projectID string, key llmprofile.Lookup) (llmprofile.View, error)
}

// Starter starts launches. After an error, the launch may run all the same.
type Starter interface {
	Start(ctx context.Context, launch workload.AgentLaunch) error
}

// Service submits the agent launches of one project.
type Service struct {
	ProjectID string
	Profiles  Profiles
	Starter   Starter
}

// Submit gives the launch an ID, and starts it if its LLM profile is ready. It returns
// the ID as soon as the launch may run, so also with [workload.ErrLaunchUnacknowledged].
func (s Service) Submit(ctx context.Context, launch workload.AgentLaunch) (string, error) {
	launch.LaunchID = typeid.New("agent_launch", time.Now(), idbytes.New())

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

	err = s.Starter.Start(ctx, launch)
	if err != nil {
		return launch.LaunchID, fmt.Errorf("agent launch %s: %w: %w",
			launch.LaunchID, workload.ErrLaunchUnacknowledged, err)
	}

	return launch.LaunchID, nil
}

func (s Service) checkProfile(ctx context.Context, launch workload.AgentLaunch) error {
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
