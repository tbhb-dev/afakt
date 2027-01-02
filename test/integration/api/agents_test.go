// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	server "go.tbhb.dev/afakt/internal/httpapi/agents"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/agents"
)

const (
	launchID       = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz"
	agentID        = "agent_01jzzzzzzzzzzzzzzzzzzzzzzz"
	pendingID      = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzy"
	launchLocation = "/api/v1/agent-launches/" + launchID + "/result"
)

type agentServer struct{}

func (s agentServer) answer(_ server.StrictHandlerFunc, _ string) server.StrictHandlerFunc {
	return func(_ context.Context, _ http.ResponseWriter, _ *http.Request, request any) (any, error) {
		switch request := request.(type) {
		case server.SubmitAgentLaunchRequestObject:
			return s.submitAgentLaunch(request)
		case server.GetAgentLaunchResultRequestObject:
			return s.getAgentLaunchResult(request)
		default:
			return nil, errWrongRequest
		}
	}
}

func (agentServer) submitAgentLaunch(request server.SubmitAgentLaunchRequestObject) (any, error) {
	if request.Body == nil || request.Body.Harness != "codex" ||
		request.Body.LlmProfile != "openai:example" {
		return nil, errWrongRequest
	}

	if request.Body.Prompt == "unacknowledged" {
		var answer server.SubmitAgentLaunch503ApplicationProblemPlusJSONResponse

		answer.Body.Code, answer.Body.Status = "TemporalUnavailable", http.StatusServiceUnavailable
		answer.Headers.Location = new(launchLocation)

		return answer, nil
	}

	return server.SubmitAgentLaunch202JSONResponse{
		Body:    agents.AgentLaunchAccepted{AgentID: agentID, LaunchID: launchID},
		Headers: server.SubmitAgentLaunch202ResponseHeaders{Location: launchLocation},
	}, nil
}

func (agentServer) getAgentLaunchResult(
	request server.GetAgentLaunchResultRequestObject,
) (any, error) {
	switch request.Id {
	case launchID:
		var answer server.GetAgentLaunchResult200JSONResponse

		answer.LaunchID, answer.WorkloadID = launchID, workloadID
		answer.Outcome, answer.Reason = agents.AgentLaunchResultOutcomeTimedOut, "TimeLimit"

		return answer, nil
	case pendingID:
		return server.GetAgentLaunchResult202JSONResponse{
			LaunchID: pendingID, Outcome: agents.AgentLaunchPendingOutcomeRunning,
		}, nil
	default:
		var answer server.GetAgentLaunchResult404ApplicationProblemPlusJSONResponse

		answer.Code, answer.Status = "LaunchNotFound", http.StatusNotFound

		return answer, nil
	}
}

func TestAgentLaunchOperations(t *testing.T) {
	t.Parallel()

	transport := serveUnix(
		t,
		server.HandlerFromMux(
			server.NewStrictHandler(nil, []server.StrictMiddlewareFunc{agentServer{}.answer}),
			http.NewServeMux(),
		),
	)

	client, err := agents.NewClientWithResponses(transport.URL(), agents.WithHTTPClient(transport))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	request := agents.AgentLaunchRequest{
		Effort: nil, HarnessSettings: nil, Model: nil, Workspace: nil, TimeLimitSeconds: nil,
		Harness:     "codex",
		LlmProfile:  "openai:example",
		ImageDigest: digest,
		Prompt:      "hello",
	}

	checkLaunchSubmission(t, client, request)
	checkLaunchResults(t, client)
	checkLaunchProblems(t, client, request)
}

func checkLaunchSubmission(
	t *testing.T,
	client *agents.ClientWithResponses,
	request agents.AgentLaunchRequest,
) {
	t.Helper()

	ctx := t.Context()

	launched, err := client.SubmitAgentLaunchWithResponse(ctx, nil, request)
	if err != nil || launched.JSON202 == nil ||
		launched.JSON202.AgentID != agentID || launched.JSON202.LaunchID != launchID ||
		launched.Headers202 == nil || launched.Headers202.Location != launchLocation {
		t.Fatalf("submit launch: %v", err)
	}
}

func checkLaunchResults(t *testing.T, client *agents.ClientWithResponses) {
	t.Helper()

	ctx := t.Context()

	ended, err := client.GetAgentLaunchResultWithResponse(ctx, launchID)
	if err != nil || ended.JSON200 == nil ||
		ended.JSON200.Outcome != agents.AgentLaunchResultOutcomeTimedOut ||
		ended.JSON200.WorkloadID != workloadID ||
		ended.JSON200.ExitCode != nil {
		t.Fatalf("read result: %v", err)
	}

	pending, err := client.GetAgentLaunchResultWithResponse(ctx, pendingID)
	if err != nil || pending.JSON202 == nil ||
		pending.JSON202.Outcome != agents.AgentLaunchPendingOutcomeRunning {
		t.Fatalf("read pending launch: %v", err)
	}
}

func checkLaunchProblems(
	t *testing.T,
	client *agents.ClientWithResponses,
	request agents.AgentLaunchRequest,
) {
	t.Helper()

	ctx := t.Context()

	_, err := client.GetAgentLaunchResultWithResponse(ctx, "absent")
	problem, isProblem := errors.AsType[*sdk.Error](err)

	if !isProblem || problem.Status != http.StatusNotFound ||
		problem.Problem.Code != "LaunchNotFound" {
		t.Errorf("read absent launch: %v", err)
	}

	request.Prompt = "unacknowledged"
	_, err = client.SubmitAgentLaunchWithResponse(ctx, nil, request)
	problem, isProblem = errors.AsType[*sdk.Error](err)

	if !isProblem || problem.Status != http.StatusServiceUnavailable ||
		problem.Problem.Code != "TemporalUnavailable" ||
		problem.Header.Get("Location") != launchLocation {
		t.Errorf("submit unacknowledged launch: %v", err)
	}
}
