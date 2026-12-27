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
	"go.tbhb.dev/afakt/internal/app/launch"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

// LaunchResults reads how launches ended.
type LaunchResults interface {
	// Result waits a short time for one launch to end, and changes nothing.
	Result(ctx context.Context, launchID string) (workload.AgentResult, error)
}

// RegisterAgentLaunches accepts launches, and reads of their results, from the server's
// own user on its Unix socket.
func RegisterAgentLaunches(
	mux *http.ServeMux, log *slog.Logger, launches launch.Service, results LaunchResults, uid int,
) error {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		return fmt.Errorf("register agent launches: %w", err)
	}

	handle := secretRoutes(mux, log, uid)
	handle("GET /api/v1/agent-launches/{id}/result", readLaunch(results))
	handle("POST /api/v1/agent-launch-requests", submitLaunch(checker, log, launches))

	return nil
}

func submitLaunch(
	checker *wirecheck.Checker, log *slog.Logger, launches launch.Service,
) secretHandler {
	return func(writer http.ResponseWriter, request *http.Request) (int, any, error) {
		raw, err := readBody(writer, request, "")
		if err != nil {
			return 0, nil, err
		}

		asked, err := decodeLaunch(checker, raw)
		if err != nil {
			return 0, nil, err
		}

		err = http.NewResponseController(writer).
			SetWriteDeadline(time.Now().Add(launch.SubmitLimit + timeout))
		if err != nil {
			return 0, nil, &profileError{"extend the launch response deadline", "", err}
		}

		launchID, err := launches.Submit(request.Context(), asked)
		if launchID == "" { // Nothing started, and the profile's store can put anything into err.
			return 0, nil, &profileError{"submit agent launch", "", err}
		}

		writer.Header().Set("Location", "/api/v1/agent-launches/"+launchID+"/result")

		if err != nil { // The failure log gets Temporal's own error, and no part of the prompt.
			return 0, nil, errors.Join(err)
		}

		log.InfoContext(request.Context(), "agent launch accepted",
			"launch_id", launchID, "worker", asked.Worker)

		return http.StatusAccepted, serverv1.AgentLaunchAccepted{LaunchId: launchID}, nil
	}
}

// readLaunch answers with the result of one launch, or says that it still runs.
func readLaunch(results LaunchResults) secretHandler {
	return func(_ http.ResponseWriter, request *http.Request) (int, any, error) {
		launchID := request.PathValue("id")

		parsed, err := typeid.Parse("agent_launch", launchID)
		if err != nil || parsed != launchID {
			return 0, nil, workload.ErrLaunchNotFound
		}

		result, err := results.Result(request.Context(), launchID)
		if errors.Is(err, workload.ErrLaunchPending) {
			return http.StatusAccepted, serverv1.AgentLaunchPending{
				LaunchId: launchID, Outcome: serverv1.AgentLaunchPendingOutcomeRunning,
			}, nil
		}

		return http.StatusOK, result, errors.Join(err)
	}
}

// decodeLaunch returns only an error safe to share with the caller. The launch has no ID yet.
func decodeLaunch(checker *wirecheck.Checker, raw []byte) (workload.AgentLaunch, error) {
	asked, err := wirecheck.Decode[serverv1.AgentLaunchRequest](checker, "AgentLaunchRequest", raw)
	if err != nil {
		return workload.AgentLaunch{}, errInvalidRequest
	}

	return workload.AgentLaunch{
		LaunchID: "", Worker: asked.Worker, Harness: asked.Harness, LLMProfile: asked.LlmProfile,
		ImageDigest: asked.ImageDigest, Prompt: asked.Prompt,
	}, nil
}
