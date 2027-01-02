// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sdk_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/agents"
)

const resultPath = "/api/v1/agent-launches/agent_launch_01kc000000e008000000000001/result"

// launches returns the client of the group agents for a server.
func launches(t *testing.T, config sdk.Config) *agents.ClientWithResponses {
	t.Helper()

	server, err := sdk.New(config)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	group, err := agents.NewClientWithResponses(server.URL(), agents.WithHTTPClient(server))
	if err != nil {
		panic(err)
	}

	return group
}

// unconfirmed answers as for a launch that the server recorded and couldn't confirm. Its
// body comes whole, or breaks off.
func unconfirmed(whole bool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		// Closing with unread request bytes can reset the connection.
		_, err := io.Copy(io.Discard, request.Body)
		if err != nil {
			panic(err)
		}

		writer.Header().Set("Location", resultPath)
		writer.Header().Set("Content-Type", "application/problem+json")

		if !whole {
			writer.Header().Set("Content-Length", "100")
		}

		writer.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(writer, `{"code":"TemporalUnavailable"}`)

		if !whole {
			_ = http.NewResponseController(writer).Flush()

			panic(http.ErrAbortHandler)
		}
	}
}

// submit sends one launch to the server at address.
func submit(t *testing.T, address string) error {
	t.Helper()

	_, err := launches(t, at(address, 0, 0)).SubmitAgentLaunchWithResponse(t.Context(),
		agents.AgentLaunchRequest{
			Effort: nil, Harness: "claude", HarnessSettings: nil, ImageDigest: "", Model: nil,
			LlmProfile: "claude-code:a", Prompt: "x", TimeLimitSeconds: nil, Workspace: nil,
		})

	return err
}

// A launch that the server recorded and couldn't confirm keeps its Location header.
func TestAnswerKeepsLocation(t *testing.T) {
	t.Parallel()

	address, requests := server(t, unconfirmed(true))
	err := submit(t, address)

	refused, answered := errors.AsType[*sdk.Error](err)
	if !answered || refused.Header.Get("Location") != resultPath || requests.Load() != 1 {
		t.Errorf("%v, %d requests", err, requests.Load())
	}
}

// Its headers also stay if the body doesn't come whole.
func TestCutAnswerKeepsLocation(t *testing.T) {
	t.Parallel()

	address, requests := server(t, unconfirmed(false))
	err := submit(t, address)

	cut, broken := errors.AsType[*sdk.CutAnswerError](err)
	if !broken || cut.Header.Get("Location") != resultPath ||
		cut.Status != http.StatusServiceUnavailable || !errors.Is(err, sdk.ErrUnknownResult) ||
		requests.Load() != 1 {
		t.Errorf("%v, %d requests", err, requests.Load())
	}
}

// A result with all of the output that a launch keeps, which JSON writes 6 times as
// long, is under the client's limit.
func TestAnswerHoldsTheLongestOutput(t *testing.T) {
	t.Parallel()

	stdout := strings.Repeat("\x01", 256<<10)
	stderr := strings.Repeat("\x01", 16<<10)

	body, err := json.Marshal(map[string]string{
		"launchID": "agent_launch_01kc000000e008000000000001", "outcome": "Succeeded",
		"stdout": stdout, "stderr": stderr,
	})
	if err != nil {
		t.Fatal(err)
	}

	address, _ := server(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write(body)
	})

	answer, err := launches(t, at(address, 0, 0)).GetAgentLaunchResultWithResponse(
		t.Context(), "agent_launch_01kc000000e008000000000001",
	)
	if err != nil || answer.JSON200 == nil || answer.JSON200.Stdout != stdout ||
		answer.JSON200.Stderr != stderr {
		t.Fatalf("%v", err)
	}
}

// A caller with a deadline of its own waits longer than the client's own limit, as for
// a submission, which a server can take 55 seconds to answer.
func TestDeadlineOutlastsTimeout(t *testing.T) {
	t.Parallel()

	const own, waited = 50 * time.Millisecond, 200 * time.Millisecond

	address, _ := server(t, func(writer http.ResponseWriter, request *http.Request) {
		select {
		case <-time.After(waited):
		case <-request.Context().Done():
		}

		_, _ = io.WriteString(writer, "late")
	})

	body, err := send(t, at(address, own, 0), http.MethodPost, time.Minute)
	if err != nil || body != "late" {
		t.Errorf("%q, %v", body, err)
	}
}
