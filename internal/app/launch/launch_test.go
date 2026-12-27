// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package launch_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/launch"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var errOutside = errors.New("no answer")

// outside answers for the profiles and for Temporal, and counts the starts.
type outside struct {
	state    llmprofile.State
	readErr  error
	startErr error
	hangs    bool // Both wait until their caller gives up.
	started  []workload.AgentLaunch
}

func (o *outside) Get(
	ctx context.Context, project string, key llmprofile.Lookup,
) (llmprofile.View, error) {
	if o.hangs {
		time.Sleep(llmprofile.LoadLimit - time.Second) // A person answers just in time.
	}

	if project != "project_1" || key.Ref.String() != "claude-code:primary" || ctx.Err() != nil {
		return llmprofile.View{}, llmprofile.ErrNotFound
	}

	var view llmprofile.View

	view.State = o.state

	return view, o.readErr
}

func (o *outside) Start(ctx context.Context, asked workload.AgentLaunch) error {
	o.started = append(o.started, asked)

	if o.hangs {
		<-ctx.Done()

		return errors.Join(ctx.Err())
	}

	return o.startErr
}

func asked() workload.AgentLaunch {
	return workload.AgentLaunch{
		LaunchID: "", Worker: "alpha", Harness: "claude", LLMProfile: "claude-code:primary",
		ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: "Reply",
	}
}

func submit(t *testing.T, fake *outside, asked workload.AgentLaunch) (string, error) {
	t.Helper()

	service := launch.Service{ProjectID: "project_1", Profiles: fake, Starter: fake}

	launchID, err := service.Submit(t.Context(), asked)
	if err != nil {
		return launchID, fmt.Errorf("submit: %w", err)
	}

	return launchID, nil
}

// A launch that can't run never reaches Temporal, and has no ID to look for.
func TestRefusal(t *testing.T) {
	t.Parallel()

	invalid := asked()
	invalid.Prompt = " "

	for _, test := range []struct {
		asked workload.AgentLaunch
		state llmprofile.State
		err   error
		want  error
	}{
		{invalid, llmprofile.StateReady, nil, workload.ErrInvalidLaunch},
		{asked(), llmprofile.StateNotLoaded, nil, llmprofile.ErrNotReady},
		{asked(), llmprofile.StateUnavailable, nil, llmprofile.ErrNotReady},
		{asked(), llmprofile.StateNeedsRotation, nil, llmprofile.ErrNotReady},
		{asked(), llmprofile.StateSecretDeleted, nil, llmprofile.ErrNotReady},
		{asked(), "", nil, llmprofile.ErrNotReady},
		{asked(), llmprofile.StateReady, errOutside, errOutside},
	} {
		fake := &outside{test.state, test.err, nil, false, nil}

		launchID, err := submit(t, fake, test.asked)
		if launchID != "" || !errors.Is(err, test.want) || len(fake.started) != 0 {
			t.Errorf("%q: got %q, %v, and %d starts", test.state, launchID, err, len(fake.started))
		}
	}
}

// The caller needs the ID even if Temporal didn't answer, because the launch may run.
func TestSubmit(t *testing.T) {
	t.Parallel()

	for _, startErr := range []error{nil, errOutside} {
		fake := &outside{llmprofile.StateReady, nil, startErr, false, nil}
		launchID, err := submit(t, fake, asked())

		want := asked()
		want.LaunchID = launchID

		if len(fake.started) != 1 || fake.started[0] != want || want.Validate() != nil ||
			!errors.Is(
				err,
				startErr,
			) || errors.Is(err, workload.ErrLaunchUnacknowledged) != (startErr != nil) {
			t.Errorf("with %v: got %q, %v, started %+v", startErr, launchID, err, fake.started)
		}
	}
}

// A slow answer about the profile takes nothing from the time for the start.
func TestLimits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := &outside{llmprofile.StateReady, nil, nil, true, nil}
		began := time.Now()
		launchID, err := submit(t, fake, asked())

		if took := time.Since(began); launchID == "" || took != launch.SubmitLimit-time.Second ||
			!errors.Is(err, workload.ErrLaunchUnacknowledged) {
			t.Errorf("got %q, %v after %v", launchID, err, took)
		}
	})
}
