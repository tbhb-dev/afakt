// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	modulesecrets "go.tbhb.dev/afakt/internal/modules/secrets"
	moduleworkloads "go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/agentheader"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/agents"
	"go.tbhb.dev/afakt/sdk/go/models"
	"go.tbhb.dev/afakt/sdk/go/secrets"
	"go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	launchPrompt     = "say ready"
	launchAnswer     = "ready\n"
	launchRepository = "https://example.test/widgets.git"
	launchPatch      = "diff --git a/f b/f\r\n\x00\xff"
	launchClaim      = "harness=codex;session=example-session;subagent=child;actor=impostor"
)

// The whole program takes a launch, stores its prompt, and creates its workload with the
// launch's repository. A stand-in worker claims it, reads the prompt as the input of its main process, and
// sends the answer, which the launch's result has. It sends no patch, so the launch fails
// with PatchMissing. A stand-in registry has the image of the launch, which the server
// checks before it creates the workload.
func TestAgentLaunchWholeProgram(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	site := vmimagetest.PrivateSite(t, "arm64")
	server := newTestServer(t)
	server.standIn = standInImage(site)
	server.start(server.workerAPIArgs()...)
	apiSocket := server.apiSocket()
	transport := unixClient(apiSocket)
	t.Cleanup(transport.CloseIdleConnections)

	member := server.joined(standInName)

	createLaunchProfile(t, transport)

	client, err := agents.NewClientWithResponses(testAPI, agents.WithHTTPClient(transport))
	if err != nil {
		t.Fatal(err)

		return
	}

	launchID := submitPaddedLaunch(t, transport,
		site.Registry.Tagged(vmimagetest.PrivateRepo, "latest").Digest.String(), launchClaim)
	workloadID := runLaunchOnStandIn(t, apiSocket, member.wire())
	checkLaunchResult(t, client, launchID, workloadID, member.id)

	server.stop()

	if code := server.exit(); code != 0 {
		t.Fatalf("the server ended with %d", code)
	}

	// The server keeps the result over a restart.
	server.start(server.args...)
	checkLaunchResult(t, client, launchID, workloadID, member.id)
	server.stop()

	if code := server.exit(); code != 0 {
		t.Fatalf("the server ended with %d", code)
	}
}

// Without a packages token, the whole server ends an agent launch at once as failed,
// with the reason, image reference, and command to store a token.
func TestAgentLaunchImageRefusalWholeProgram(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server := newTestServer(t)
	server.start(server.workerAPIArgs()...)
	transport := unixClient(server.apiSocket())
	t.Cleanup(transport.CloseIdleConnections)

	createLaunchProfile(t, transport)

	client, err := agents.NewClientWithResponses(testAPI, agents.WithHTTPClient(transport))
	if err != nil {
		t.Fatal(err)

		return
	}

	digest := "sha256:" + strings.Repeat("b", 64)
	image := moduleworkloads.PrivateImage + "@" + digest
	launchID := submitPaddedLaunch(t, transport, digest, "")

	got := awaitLaunchResult(t, client, launchID)
	if got.RequesterClaims != nil {
		t.Errorf("launch without claims got %v", *got.RequesterClaims)
	}

	if got.Outcome != agents.AgentLaunchResultOutcomeFailed ||
		got.Reason != "ImageTokenMissing" || got.WorkloadID != "" || got.Message == nil ||
		!strings.Contains(*got.Message, image) ||
		!strings.Contains(*got.Message, "afakt-next secret create github-packages-token NAME") {
		t.Fatalf("result: %+v", got)
	}

	server.stop()

	if code := server.exit(); code != 0 {
		t.Fatalf("the server ended with %d", code)
	}
}

// anySignature is a check of signatures that accepts each image.
type anySignature struct{}

func (anySignature) VerifyImage(context.Context, string, [][]byte, string) error { return nil }

// withImageToken grants the token of the stand-in registry. The server saves a packages
// token only after GitHub has confirmed it.
type withImageToken struct{ modulesecrets.WorkloadGrants }

func (withImageToken) GrantImagePull(context.Context, string) (modulesecrets.Grant, error) {
	return modulesecrets.NewGrant("grant", "secret", 1, []byte(vmimagetest.PrivateToken)), nil
}

// standInImage replaces ghcr.io with registry, and grants a token for it.
func standInImage(registry http.RoundTripper) func(*workloadsserver.Deps) {
	return func(server *workloadsserver.Deps) {
		server.Secrets = withImageToken{server.Secrets}
		server.Registry, server.Signatures = registry, anySignature{}
	}
}

// runLaunchOnStandIn waits for the workload of the one launch, and is its worker. It
// returns the workload's ID.
func runLaunchOnStandIn(t *testing.T, apiSocket string, work *worker.ClientWithResponses) string {
	t.Helper()

	people := workloadsClient(t, apiSocket)

	record := awaitWorkload(t, people)
	claim := offerTestInstance(t, work, record.FirstInstanceID)

	claimed, err := work.ClaimInstanceWithResponse(t.Context(), record.FirstInstanceID, claim)
	if err != nil || claimed == nil || claimed.JSON200 == nil || claimed.JSON200.Receipt == nil {
		t.Fatalf("claim the launch's instance: %v", err)

		return ""
	}

	checkLaunchReceipt(t, claimed.JSON200.Receipt)

	input, err := work.ReadWorkloadInstanceInputWithResponse(t.Context(), record.FirstInstanceID,
		&worker.ReadWorkloadInstanceInputParams{
			Run: claim.Run, Reservation: claim.Reservation,
		})
	if err != nil || input == nil || string(input.Body) != launchPrompt {
		t.Fatalf("read the input: %v", err)

		return ""
	}

	storeLaunchPatch(t, work, record.FirstInstanceID, claim)
	finishTestInstance(t, work, record.FirstInstanceID, claim, launchAnswer)

	return record.Id
}

// storeLaunchPatch sends the patch of the launch's instance, as its worker does before
// it reports the end.
func storeLaunchPatch(
	t *testing.T, work *worker.ClientWithResponses, instanceID string,
	claim worker.InstanceClaimRequest,
) {
	t.Helper()

	stored, err := work.StoreInstancePatchWithBodyWithResponse(t.Context(), instanceID,
		&worker.StoreInstancePatchParams{
			Run: claim.Run, Reservation: claim.Reservation, Digest: "sha256:" + launchPatchDigest(),
		}, "application/octet-stream", strings.NewReader(launchPatch))
	if err != nil || stored == nil || stored.StatusCode() != http.StatusOK {
		t.Fatalf("store the patch: %v", err)
	}
}

// workloadsClient reads workloads on the API's socket, as a person does.
func workloadsClient(t *testing.T, apiSocket string) *workloads.ClientWithResponses {
	t.Helper()

	api, err := sdk.New(workloadSocket(apiSocket))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	people, err := workloads.NewClientWithResponses(api.URL(), workloads.WithHTTPClient(api))
	if err != nil {
		panic(err)
	}

	return people
}

// checkLaunchReceipt checks that the worker gets the prompt as stored input, and
// the launch's repository.
func checkLaunchReceipt(t *testing.T, receipt *worker.InstanceClaimReceipt) {
	t.Helper()

	if receipt.StdinContent == nil || receipt.StdinContent.Size != len(launchPrompt) ||
		strings.Contains(strings.Join(receipt.Command, " "), launchPrompt) ||
		receipt.Workspace == nil || receipt.Workspace.Git.Repository != launchRepository {
		t.Fatalf("the receipt is %+v", receipt)
	}
}

// awaitWorkload waits for the launch's workflow to create the one workload.
func awaitWorkload(t *testing.T, client *workloads.ClientWithResponses) workloads.Workload {
	t.Helper()

	var missing workloads.Workload

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	for {
		page, err := client.ListWorkloadsWithResponse(ctx,
			&workloads.ListWorkloadsParams{Limit: nil, After: nil})
		if err != nil || page == nil || page.JSON200 == nil {
			t.Fatalf("list the workloads: %v", err)

			return missing
		}

		if len(page.JSON200.Workloads) == 1 {
			return readWorkload(t, client, page.JSON200.Workloads[0].Id)
		}

		select {
		case <-ctx.Done():
			t.Fatal("the launch got no workload")

			return missing
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func readWorkload(
	t *testing.T, client *workloads.ClientWithResponses, workloadID string,
) workloads.Workload {
	t.Helper()

	var missing workloads.Workload

	record, err := client.GetWorkloadWithResponse(t.Context(), workloadID)
	if err != nil || record == nil || record.JSON200 == nil {
		t.Fatalf("read the workload: %v", err)

		return missing
	}

	return *record.JSON200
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
func submitPaddedLaunch(t *testing.T, transport *http.Client, imageDigest, header string) string {
	t.Helper()

	request := strings.Repeat(" ", 1200<<10) +
		`{"harness":"claude","llmProfile":"claude-code:route-test","imageDigest":"` +
		imageDigest + `","prompt":"` + launchPrompt + `",` +
		`"workspace":{"git":{"repository":"` + launchRepository + `"}}}`

	status, body := doBody(t, transport, testAPI+"/api/v1/agent-launch-requests", request, header)

	_, rest, found := strings.Cut(body, `"launchID":"`)
	launchID, _, ended := strings.Cut(rest, `"`)

	if status != http.StatusAccepted || !found || !ended {
		t.Fatalf("submit: %d %s", status, body)
	}

	if header != "" && !strings.Contains(body, `"value":"example-session"`) {
		t.Errorf("claims missing from acceptance: %s", body)
	}

	return launchID
}

func doBody(t *testing.T, transport *http.Client, address, body, header string) (int, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, address, strings.NewReader(body),
	)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	request.Header.Set("Content-Type", "application/json")

	if header != "" {
		request.Header.Set(agentheader.Name, header)
	}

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

func launchPatchDigest() string {
	sum := sha256.Sum256([]byte(launchPatch))

	return hex.EncodeToString(sum[:])
}

// checkLaunchResult also fetches the patch that the result names, over the same socket.
func checkLaunchResult(
	t *testing.T, client *agents.ClientWithResponses, launchID, workloadID, workerID string,
) {
	t.Helper()

	got := awaitLaunchResult(t, client, launchID)

	want := agents.AgentLaunchResult{
		LaunchID: launchID, Worker: workerID, WorkloadID: workloadID,
		Outcome: agents.AgentLaunchResultOutcomeSucceeded, Reason: "",
		ExitCode: new(0), Stdout: launchAnswer, Stderr: "", Message: nil,
		Patch:     &agents.AgentLaunchPatch{Size: len(launchPatch), Sha256: launchPatchDigest()},
		Requester: got.Requester, RequesterClaims: got.RequesterClaims,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("result: %+v", got)
	}

	patch, err := client.GetAgentLaunchPatchWithResponse(t.Context(), launchID)
	if err != nil || patch == nil || string(patch.Body) != launchPatch {
		t.Fatalf("patch: %v", err)
	}

	checkLaunchAttribution(t, got)
}

func checkLaunchAttribution(t *testing.T, got agents.AgentLaunchResult) {
	t.Helper()

	self, err := sockets.Self()
	if err != nil || got.Requester == nil || *got.Requester != self || got.RequesterClaims == nil {
		t.Fatalf(
			"requester or claims missing: requester=%v claims=%v err=%v",
			got.Requester,
			got.RequesterClaims,
			err,
		)

		return
	}

	const exampleSource = agents.AgentRequesterClaimSourceNameClient

	want := []agents.AgentRequesterClaim{
		{Name: "agent.harness", Value: "codex", SourceName: exampleSource},
		{Name: "agent.session", Value: "example-session", SourceName: exampleSource},
		{Name: "agent.subagent", Value: "child", SourceName: exampleSource},
		{
			Name:       "agent.session_hash",
			Value:      "sha-256-64:e43a48a0bbd65fcb",
			SourceName: exampleSource,
		},
		{
			Name:       "agent.subagent_hash",
			Value:      "sha-256-64:ddc9e669194254ce",
			SourceName: exampleSource,
		},
	}

	if !slices.Equal(*got.RequesterClaims, want) {
		t.Errorf("got claims %+v, want %+v", *got.RequesterClaims, want)
	}

	t.Logf("launch %s requester=%s claims=%+v", got.LaunchID, *got.Requester, *got.RequesterClaims)
}

func awaitLaunchResult(
	t *testing.T, client *agents.ClientWithResponses, launchID string,
) agents.AgentLaunchResult {
	t.Helper()

	var none agents.AgentLaunchResult

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	for {
		response, err := client.GetAgentLaunchResultWithResponse(ctx, launchID,
			func(_ context.Context, request *http.Request) error {
				request.Header.Set(agentheader.Name, "harness=antigravity;session=reader-session")

				return nil
			})
		if err != nil || response == nil {
			t.Fatal(err)

			return none
		}

		if response.StatusCode() == http.StatusAccepted {
			continue
		}

		if response.JSON200 == nil {
			t.Fatalf("result: %d %s", response.StatusCode(), response.Body)

			return none
		}

		return *response.JSON200
	}
}
