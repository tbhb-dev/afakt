// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/health"
	app "go.tbhb.dev/afakt/internal/app/agent"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

// RegisterAgentLaunches accepts launches, and reads of their results, from the server's
// own user on its Unix socket.
func RegisterAgentLaunches(
	mux *http.ServeMux, log *slog.Logger, launches app.Service, uid int,
) error {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		return fmt.Errorf("register agent launches: %w", err)
	}

	handle := secretRoutes(mux, log, uid)
	handle("GET /api/v1/agent-launches/{id}/result", readLaunch(launches))
	handle(
		"POST /api/v1/agent-launch-requests",
		submitLaunch(checker.Within(maxLaunch), log, launches),
	)

	return nil
}

func submitLaunch(
	checker *wirecheck.Checker, log *slog.Logger, launches app.Service,
) secretHandler {
	return func(writer http.ResponseWriter, request *http.Request) (int, any, error) {
		raw, err := readBody(writer, request, "", maxLaunch)
		if err != nil {
			return 0, nil, err
		}

		asked, folder, err := decodeLaunch(checker, raw)
		if err != nil {
			return 0, nil, err
		}

		err = http.NewResponseController(writer).
			SetWriteDeadline(time.Now().Add(app.SubmitLimit + health.Timeout))
		if err != nil {
			return 0, nil, &profileError{"extend the launch response deadline", "", err}
		}

		launchID, err := launches.Submit(request.Context(), asked, folder)
		if launchID == "" { // Nothing started, and the profile's store can put anything into err.
			return 0, nil, &profileError{"submit agent launch", wrongLaunchField(err), err}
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
func readLaunch(launches app.Service) secretHandler {
	return func(_ http.ResponseWriter, request *http.Request) (int, any, error) {
		launchID := request.PathValue("id")

		result, err := launches.Result(request.Context(), launchID)
		if errors.Is(err, agent.ErrLaunchPending) {
			return http.StatusAccepted, serverv1.AgentLaunchPending{
				LaunchId: launchID, Outcome: serverv1.AgentLaunchPendingOutcomeRunning,
			}, nil
		}

		return http.StatusOK, serverv1.AgentLaunchResult{
			LaunchId: result.LaunchID, Worker: result.Worker, WorkloadId: result.WorkloadID,
			Outcome:  serverv1.AgentLaunchResultOutcome(result.Outcome),
			ExitCode: result.ExitCode, Stdout: result.Stdout, Stderr: result.Stderr,
			Reason: result.Reason,
		}, errors.Join(err)
	}
}

// decodeLaunch returns a launch without an ID, and the folder of its repository. Its error
// is safe to share with the caller.
func decodeLaunch(checker *wirecheck.Checker, raw []byte) (agent.Launch, string, error) {
	asked, err := wirecheck.Decode[serverv1.AgentLaunchRequest](checker, "AgentLaunchRequest", raw)
	if err != nil {
		return agent.Launch{}, "", errInvalidRequest
	}

	model, err := given("model", asked.Model)
	if err != nil {
		return agent.Launch{}, "", err
	}

	effort, err := given("effort", asked.Effort)
	if err != nil {
		return agent.Launch{}, "", err
	}

	var repository serverv1.AgentLaunchRepository
	if asked.Repository != nil {
		repository = *asked.Repository
	}

	limit := 0 // Submit puts in the default.
	if asked.TimeLimitSeconds != nil {
		limit = *asked.TimeLimitSeconds
	}

	launch := agent.Launch{
		LaunchID: "", Worker: asked.Worker, Harness: asked.Harness, LLMProfile: asked.LlmProfile,
		ImageDigest: asked.ImageDigest, RepositoryCommit: repository.Commit, Prompt: asked.Prompt,
		TimeLimitSeconds: limit, Model: model, Effort: effort,
	}
	launch.HarnessSettings.AllowedCommands = allowedCommands(asked.HarnessSettings)

	return launch, repository.Folder, nil
}

func allowedCommands(settings *serverv1.AgentHarnessSettings) []agent.AllowedCommand {
	if settings == nil || settings.AllowedCommands == nil {
		return nil
	}

	commands := make([]agent.AllowedCommand, len(*settings.AllowedCommands))
	for i, entry := range *settings.AllowedCommands {
		commands[i].Command = entry.Command
		if entry.RefusedOptions != nil {
			commands[i].RefusedOptions = *entry.RefusedOptions
		}
	}

	return commands
}

// given returns the text of an optional field. It refuses an empty one, which a launch
// would read as left out.
func given(field string, text *string) (string, error) {
	switch {
	case text == nil:
		return "", nil
	case *text == "":
		return "", badField(field)
	default:
		return *text, nil
	}
}

// wrongLaunchField names the field of a request that a refused launch is about.
func wrongLaunchField(err error) string {
	invalid, ok := errors.AsType[*agent.FieldError](err)

	switch {
	case !ok:
		return ""
	case invalid.Field == "worker name":
		return "worker"
	default:
		return invalid.Field
	}
}
