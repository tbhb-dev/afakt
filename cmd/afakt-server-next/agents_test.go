// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/sdk/go/agents"
	"go.tbhb.dev/afakt/sdk/go/models"
	"go.tbhb.dev/afakt/sdk/go/secrets"
)

// The whole program takes a launch, runs its workflow, and answers with its result.
// Workloads can give a workload no input yet, so the launch ends as failed.
func TestAgentLaunchWholeProgram(t *testing.T) {
	skipWhileCallersAreRefused(t)

	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()
	args := []string{"--data-dir=" + dir, "--secrets-key-file=" + writeTestKeyFile(t, dir)}
	transport := unixClient(filepath.Join(dir, apiSocketFile))
	t.Cleanup(transport.CloseIdleConnections)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	_, done := startServerWithLogs(ctx, t, args, defaultModules())

	createLaunchProfile(t, transport)

	client, err := agents.NewClientWithResponses(testAPI, agents.WithHTTPClient(transport))
	if err != nil {
		t.Fatal(err)

		return
	}

	launchID := submitPaddedLaunch(t, transport)
	checkInputUnsupported(t, client, launchID)

	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("the server ended with %d", code)
	}

	// The server keeps the result over a restart.
	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	_, done = startServerWithLogs(ctx, t, args, defaultModules())
	checkInputUnsupported(t, client, launchID)
	stop()

	if code := <-done; code != 0 {
		t.Fatalf("the server ended with %d", code)
	}
}

// createLaunchProfile saves a sign-in of Claude Code and a profile of it.
func createLaunchProfile(t *testing.T, transport *http.Client) {
	t.Helper()

	secretClient, err := secrets.NewClientWithResponses(testAPI, secrets.WithHTTPClient(transport))
	if err != nil || secretClient == nil {
		t.Fatal(err)

		return
	}

	modelClient, err := models.NewClientWithResponses(testAPI, models.WithHTTPClient(transport))
	if err != nil || modelClient == nil {
		t.Fatal(err)

		return
	}

	claude := createRouteSecret(
		t, secretClient, "claude", "claude-code-oauth-token", testClaudeAuth, true,
	)
	createRouteProfile(t, modelClient, claude)
}

// submitPaddedLaunch sends a request over the server's usual limit of a body, which the
// route of a launch allows, and returns the launch's ID.
func submitPaddedLaunch(t *testing.T, transport *http.Client) string {
	t.Helper()

	request := strings.Repeat(" ", 1200<<10) +
		`{"harness":"claude","llmProfile":"claude-code:route-test","imageDigest":"sha256:` +
		strings.Repeat("a", 64) + `","prompt":"say ready"}`

	status, body := doBody(t, transport, testAPI+"/api/v1/agent-launch-requests", request)

	_, rest, found := strings.Cut(body, `"launchID":"`)
	launchID, _, ended := strings.Cut(rest, `"`)

	if status != http.StatusAccepted || !found || !ended {
		t.Fatalf("submit: %d %s", status, body)
	}

	return launchID
}

func doBody(t *testing.T, transport *http.Client, address, body string) (int, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, address, strings.NewReader(body),
	)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := transport.Do(request)
	if err != nil {
		panic(err)
	}

	defer func() { _ = response.Body.Close() }()

	answer, err := io.ReadAll(response.Body)
	if err != nil {
		panic(err)
	}

	return response.StatusCode, string(answer)
}

func checkInputUnsupported(t *testing.T, client *agents.ClientWithResponses, launchID string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	for {
		response, err := client.GetAgentLaunchResultWithResponse(ctx, launchID)
		if err != nil || response == nil {
			t.Fatal(err)

			return
		}

		if response.StatusCode() == http.StatusAccepted {
			continue
		}

		got := response.JSON200
		if got == nil || got.Outcome != agents.AgentLaunchResultOutcomeFailed ||
			got.Reason != "WorkloadInputUnsupported" || got.WorkloadID != "" || got.Worker != "" {
			t.Fatalf("result: %d %s", response.StatusCode(), response.Body)
		}

		return
	}
}
