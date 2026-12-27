// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const launchStartLimit = 5 * time.Second

var (
	errProfileNotReady     = errors.New("profile is not ready")
	errTemporalUnavailable = errors.New("launch start was not acknowledged")
)

// AgentStarter is the handlers' way to Temporal, for starts and for reads.
type AgentStarter interface {
	Start(ctx context.Context, launch workload.AgentLaunch) error
	// Result waits a short time for one launch to end, and changes nothing.
	Result(ctx context.Context, launchID string) (workload.AgentResult, error)
}

// RegisterAgentLaunches accepts launches, and reads of their results, from the server's
// own user on its Unix socket.
func RegisterAgentLaunches(
	mux *http.ServeMux, log *slog.Logger, projectID string,
	profiles LLMProfileService, starter AgentStarter, uid int,
) error {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		return fmt.Errorf("register agent launches: %w", err)
	}

	handle := secretRoutes(mux, log, uid)
	handle("GET /api/v1/agent-launches/{id}/result", readLaunch(starter))
	handle("POST /api/v1/agent-launch-requests", func(
		writer http.ResponseWriter, request *http.Request,
	) (int, any, error) {
		raw, err := readBody(writer, request, "")
		if err != nil {
			return 0, nil, err
		}

		launch, err := decodeLaunch(checker, raw)
		if err != nil {
			return 0, nil, err
		}

		err = http.NewResponseController(writer).
			SetWriteDeadline(time.Now().Add(maxView + launchStartLimit + timeout))
		if err != nil {
			return 0, nil, &profileError{"extend the launch response deadline", "", err}
		}

		ref, _ := llmprofile.ParseRef(launch.LLMProfile) // Already validated.

		viewCtx, cancelView := context.WithTimeout(request.Context(), maxView)
		defer cancelView()

		view, err := profiles.Get(viewCtx, projectID, llmprofile.Lookup{ID: "", Ref: ref})
		if err != nil {
			return 0, nil, &profileError{"read launch profile", "", err}
		}

		if view.State != llmprofile.StateReady {
			return 0, nil, errProfileNotReady
		}

		writer.Header().Set("Location", "/api/v1/agent-launches/"+launch.LaunchID+"/result")

		startCtx, cancelStart := context.WithTimeout(request.Context(), launchStartLimit)
		defer cancelStart()

		err = starter.Start(startCtx, launch)
		if err != nil {
			// The failure log gets Temporal's own error. This adds no part of the prompt.
			return 0, nil, fmt.Errorf("agent launch %s: %w: %w",
				launch.LaunchID, errTemporalUnavailable, err)
		}

		log.InfoContext(request.Context(), "agent launch accepted",
			"launch_id", launch.LaunchID, "worker", launch.Worker)

		return http.StatusAccepted, serverv1.AgentLaunchAccepted{LaunchId: launch.LaunchID}, nil
	})

	return nil
}

// readLaunch answers with the result of one launch, or says that it still runs.
func readLaunch(starter AgentStarter) secretHandler {
	return func(_ http.ResponseWriter, request *http.Request) (int, any, error) {
		launchID := request.PathValue("id")

		parsed, err := typeid.Parse("agent_launch", launchID)
		if err != nil || parsed != launchID {
			return 0, nil, workload.ErrLaunchNotFound
		}

		result, err := starter.Result(request.Context(), launchID)
		if errors.Is(err, workload.ErrLaunchPending) {
			return http.StatusAccepted, serverv1.AgentLaunchPending{
				LaunchId: launchID, Outcome: serverv1.AgentLaunchPendingOutcomeRunning,
			}, nil
		}

		return http.StatusOK, result, errors.Join(err)
	}
}

// decodeLaunch returns only an error safe to share with the caller.
func decodeLaunch(checker *wirecheck.Checker, raw []byte) (workload.AgentLaunch, error) {
	asked, err := wirecheck.Decode[serverv1.AgentLaunchRequest](checker, "AgentLaunchRequest", raw)
	if err != nil {
		return workload.AgentLaunch{}, errInvalidRequest
	}

	launch := workload.AgentLaunch{
		LaunchID: typeid.New("agent_launch", time.Now(), idbytes.New()), Worker: asked.Worker,
		Harness: asked.Harness, LLMProfile: asked.LlmProfile,
		ImageDigest: asked.ImageDigest, Prompt: asked.Prompt,
	}
	if launch.Validate() != nil {
		return workload.AgentLaunch{}, errInvalidRequest
	}

	return launch, nil
}
