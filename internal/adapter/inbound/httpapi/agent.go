// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const launchStartLimit = 5 * time.Second

var (
	errProfileNotReady     = errors.New("profile is not ready")
	errTemporalUnavailable = errors.New("launch start was not acknowledged")
)

// AgentStarter submits a launch and waits for its acknowledgement.
type AgentStarter interface {
	Start(ctx context.Context, launch workload.AgentLaunch) error
}

// RegisterAgentLaunches accepts launches from the server's own user on its Unix socket.
func RegisterAgentLaunches(
	mux *http.ServeMux, log *slog.Logger, projectID string,
	profiles LLMProfileService, starter AgentStarter, uid int,
) error {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		return fmt.Errorf("register agent launches: %w", err)
	}

	secretRoutes(mux, log, uid)("POST /api/v1/agent-launch-requests", func(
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
			// Temporal's errors don't repeat a workflow's input, which holds the prompt.
			log.ErrorContext(request.Context(), "agent launch not acknowledged",
				"launch_id", launch.LaunchID, "worker", launch.Worker, "error", err)

			return 0, nil, errTemporalUnavailable
		}

		log.InfoContext(request.Context(), "agent launch accepted",
			"launch_id", launch.LaunchID, "worker", launch.Worker)

		return http.StatusAccepted, serverv1.AgentLaunchAccepted{LaunchId: launch.LaunchID}, nil
	})

	return nil
}

// decodeLaunch returns only an error safe to share with the caller.
func decodeLaunch(checker *wirecheck.Checker, raw []byte) (workload.AgentLaunch, error) {
	asked, schemaErr := wirecheck.Decode[serverv1.AgentLaunchRequest](checker, "AgentLaunchRequest", raw)
	if schemaErr != nil {
		// The schema doesn't say which field is over its limit, so ask the domain below.
		// This decode still refuses unknown and repeated fields.
		asked = serverv1.AgentLaunchRequest{} //nolint:exhaustruct_v5 // The decode below fills it.

		err := json.Unmarshal(raw, &asked, json.RejectUnknownMembers(true))
		if err != nil {
			return workload.AgentLaunch{}, errInvalidRequest
		}
	}

	launch := workload.AgentLaunch{
		LaunchID: typeid.New("agent_launch", time.Now()), Worker: asked.Worker,
		Harness: asked.Harness, LLMProfile: asked.LlmProfile,
		ImageDigest: asked.ImageDigest, Prompt: asked.Prompt,
	}
	err := launch.Validate()
	if bad, ok := errors.AsType[*workload.LaunchFieldError](err); ok {
		return workload.AgentLaunch{}, &profileError{
			"read " + bad.Field, bad.Field, errors.Join(errInvalidRequest, bad),
		}
	}

	if err != nil || schemaErr != nil {
		return workload.AgentLaunch{}, errInvalidRequest
	}

	return launch, nil
}
