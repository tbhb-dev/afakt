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

// client returns the client of the group agents for a server.
func client(t *testing.T, config sdk.Config) *agents.ClientWithResponses {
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

// A launch that the server recorded and couldn't confirm keeps its Location header,
// also if the body doesn't come whole.
func TestAnswerKeepsLocation(t *testing.T) {
	t.Parallel()

	for name, whole := range map[string]bool{"whole": true, "cut": false} {
		address, requests := server(t, func(writer http.ResponseWriter, _ *http.Request) {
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
		})

		_, err := client(t, at(address, 0, 0)).SubmitAgentLaunchWithResponse(t.Context(),
			agents.AgentLaunchRequest{
				Effort: nil, Harness: "claude", HarnessSettings: nil, ImageDigest: "", Model: nil,
				LlmProfile: "claude-code:a", Prompt: "x", TimeLimitSeconds: nil, Workspace: nil,
			})

		var header http.Header

		refused, answered := errors.AsType[*sdk.Error](err)
		cut, broken := errors.AsType[*sdk.CutAnswerError](err)

		switch {
		case answered && whole:
			header = refused.Header
		case broken && !whole:
			header = cut.Header
			if cut.Status != http.StatusServiceUnavailable || !errors.Is(err, sdk.ErrUnknownResult) {
				t.Errorf("%s: %d, %v", name, cut.Status, err)
			}
		}

		if header.Get("Location") != resultPath || requests.Load() != 1 {
			t.Errorf("%s: %v, %d requests", name, err, requests.Load())
		}
	}
}

// A result with all of the output that a launch keeps, which JSON writes 6 times as
// long, is under the client's limit.
func TestAnswerHoldsTheLongestOutput(t *testing.T) {
	t.Parallel()

	stdout := strings.Repeat("\x01", 256<<10)
	stderr := strings.Repeat("\x01", 16<<10)

	address, _ := server(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")

		_ = json.NewEncoder(writer).Encode(map[string]any{
			"launchID": "agent_launch_01kc000000e008000000000001", "worker": "", "workloadID": "",
			"outcome": "Succeeded", "exitCode": 0, "reason": "", "stdout": stdout, "stderr": stderr,
		})
	})

	answer, err := client(t, at(address, 0, 0)).GetAgentLaunchResultWithResponse(
		t.Context(), "agent_launch_01kc000000e008000000000001")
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
