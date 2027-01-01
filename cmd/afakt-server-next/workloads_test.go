// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	secretsserver "go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workload"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	fixtureValue   = "ghp_workload_integration_fixture" // Made up.
	fixtureSecret  = "smoke-github"
	fixtureOutput  = "hello world\n"
	fixtureProfile = "claude-code:primary"
)

// storedTokens adds a route that stores the fixture token over the same Unix
// listener, and skips no part of the real secrets module. A name in the query stores
// the token of the request under that name.
func storedTokens(module *secretsserver.Module, deps moduleDeps) {
	deps.apiMux.HandleFunc(
		"POST /fixture/github-token",
		func(response http.ResponseWriter, request *http.Request) {
			value, err := io.ReadAll(request.Body)
			if err != nil {
				response.WriteHeader(http.StatusBadRequest)

				return
			}

			var record secrets.Secret

			record.ProjectID, record.Name = projects.DefaultID, fixtureSecret
			if name := request.URL.Query().Get("name"); name != "" {
				record.Name = name
			}

			record.Type = secrets.GitHubToken
			token := secrets.TextData(secrets.GitHubToken.Field(), string(value))

			_, err = module.Facade().Create(request.Context(), secrets.NewSecret{
				Record: record, Data: token, SkipCheck: false, Actor: "uid:fixture",
			})
			if err != nil {
				deps.log.ErrorContext(request.Context(), "store fixture token", "error", err)
				response.WriteHeader(http.StatusInternalServerError)

				return
			}

			response.WriteHeader(http.StatusCreated)
		},
	)
}

func workloadSocket(path string) sdk.Config {
	return sdk.Config{
		Address: "",
		Socket:  path,
		CheckPeer: func(conn *net.UnixConn) error {
			return sockets.CheckPeer(conn)
		},
		Timeout: 15 * time.Second, MaxAnswer: 0,
	}
}

func storeFixtureToken(t *testing.T, client *sdk.Client) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		client.URL()+"/fixture/github-token", strings.NewReader(fixtureValue))
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	checkWorkloadResponse(t, body, resp.StatusCode, http.StatusCreated)
}

func workloadError(err error) string {
	return strings.ReplaceAll(err.Error(), fixtureValue, "[redacted]")
}

func checkWorkloadResponse(t *testing.T, body []byte, got, want int) {
	t.Helper()

	if bytes.Contains(body, []byte(fixtureValue)) {
		t.Fatal("a response exposed the token")
	}

	if got != want {
		t.Fatalf("status %d, want %d, body %s", got, want, body)
	}
}

func TestWorkloadsWholeProgram(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server := newTestServer(t)
	server.fixtures = storedTokens
	server.start(server.workerAPIArgs()...)

	dir := server.dir
	apiSocket, linkSocket := server.apiSocket(), filepath.Join(dir, linkSocketFile)
	assertPrivatePaths(t, dir, apiSocket, linkSocket)
	assertWorkloadSocketPeers(t, apiSocket, linkSocket)
	assertLinkHTTP2(t, linkSocket)

	api, err := sdk.New(workloadSocket(apiSocket))
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	storeFixtureToken(t, api)

	people, err := workloads.NewClientWithResponses(api.URL(), workloads.WithHTTPClient(api))
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	member := server.joined("studio")
	work := member.wire()

	record := createTestWorkload(t, people)
	claim := claimTestInstance(t, work, record.FirstInstanceID)
	checkInstanceToken(t, member, record.FirstInstanceID, claim)
	finishTestInstance(t, work, record.FirstInstanceID, claim, fixtureOutput)
	checkFinishedWorkload(t, people, record)
	checkWorkloadShutdown(t, server)

	server.fixtures = nil
	server.start(server.args...)
	checkFinishedWorkload(t, people, record)
	checkWorkloadShutdown(t, server)
}

func assertWorkloadSocketPeers(t *testing.T, paths ...string) {
	t.Helper()

	for _, path := range paths {
		conn, err := new(net.Dialer).DialContext(t.Context(), "unix", path)
		if err != nil {
			t.Fatal(workloadError(err))

			return
		}

		socket, ok := conn.(*net.UnixConn)
		if !ok {
			_ = conn.Close()

			t.Fatal("expected a Unix connection")
		}

		same := sockets.CheckPeer(socket)
		_ = conn.Close()

		if same != nil {
			t.Fatalf("socket peer check for %s: %v", path, same)
		}
	}
}

// A workload's proxy sends model requests over unencrypted HTTP/2, so the real
// listener of link.sock has to accept it on the route of those requests.
func assertLinkHTTP2(t *testing.T, socket string) {
	t.Helper()

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true) // Nothing else, so HTTP/1.1 can't stand in.

	transport := new(http.Transport)
	transport.Protocols = &protocols
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "unix", socket)
	}

	defer transport.CloseIdleConnections()

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, "http://afakt"+modelsLinkRoute[len("POST "):], http.NoBody,
	)
	if err != nil {
		t.Fatal(err)

		return
	}

	answer, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatalf("model request over unencrypted HTTP/2: %v", err)

		return
	}

	defer func() { _ = answer.Body.Close() }()

	if answer.ProtoMajor != 2 || answer.StatusCode == http.StatusNotFound {
		t.Fatalf("model request answered HTTP/%d with %d", answer.ProtoMajor, answer.StatusCode)
	}
}

// fixtureInput is the largest input that there is, far over the usual limit of a
// request's body.
func fixtureInput() []byte { return bytes.Repeat([]byte("prompt!\n"), 1<<20) }

func storeTestInput(
	t *testing.T, client *workloads.ClientWithResponses,
) workloads.WorkloadContentRef {
	t.Helper()

	var missing workloads.WorkloadContentRef

	input := fixtureInput()
	params := &workloads.CreateWorkloadInputParams{
		Size:   strconv.Itoa(len(input)),
		Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(input)),
	}

	stored, err := client.CreateWorkloadInputWithBodyWithResponse(
		t.Context(), params, "application/octet-stream", bytes.NewReader(input),
	)
	if err != nil {
		t.Fatal(workloadError(err))

		return missing
	}

	checkWorkloadResponse(t, stored.Body, stored.StatusCode(), http.StatusCreated)

	if stored.JSON201 == nil {
		t.Fatal("missing stored input")

		return missing
	}

	return *stored.JSON201
}

// The worker that holds the claim gets all of the input, and nobody else does.
func checkInstanceInput(
	t *testing.T, client *worker.ClientWithResponses, instanceID string,
	claim worker.InstanceClaimRequest,
) {
	t.Helper()

	params := &worker.ReadWorkloadInstanceInputParams{
		Run: claim.Run, Reservation: claim.Reservation,
	}

	answer, err := client.ReadWorkloadInstanceInputWithResponse(t.Context(), instanceID, params)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	if answer == nil || !bytes.Equal(answer.Body, fixtureInput()) {
		t.Fatal("the worker didn't get the whole input")
	}

	params.Reservation++

	_, err = client.ReadWorkloadInstanceInputWithResponse(t.Context(), instanceID, params)

	refused, ok := errors.AsType[*sdk.Error](err)
	if !ok || refused.Status != http.StatusConflict {
		t.Fatalf("another reservation got %v", err)
	}
}

func createTestWorkload(t *testing.T, client *workloads.ClientWithResponses) workloads.Workload {
	t.Helper()

	var missing workloads.Workload

	input := storeTestInput(t, client)

	spec := workloads.WorkloadSpec{
		Type:      workloads.WorkloadSpecTypeJob,
		Resources: workloads.WorkloadResources{Vcpus: 2, Memory: guestMemory},
		Containers: []workloads.WorkloadContainer{{
			Name: mainContainer, Image: "alpine@sha256:" + strings.Repeat("1", 64),
			Command:      []string{"printf", fixtureOutput},
			StdinContent: &input,
		}},
		LlmProfile: new(fixtureProfile),
		Credentials: new([]workloads.WorkloadCredential{
			{
				Name: "forge",
				GithubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
					SecretName: fixtureSecret,
				},
				Placeholder: nil,
			},
		}),
		Workspace: nil,
	}

	created, err := client.CreateWorkloadWithResponse(t.Context(), spec)
	if err != nil {
		t.Fatal(workloadError(err))

		return missing
	}

	checkWorkloadResponse(t, created.Body, created.StatusCode(), http.StatusCreated)

	if created.JSON201 == nil {
		t.Fatal("missing created workload")

		return missing
	}

	return *created.JSON201
}

func offerTestInstance(
	t *testing.T,
	client *worker.ClientWithResponses,
	instanceID string,
) worker.InstanceClaimRequest {
	t.Helper()

	var missing worker.InstanceClaimRequest

	size := worker.WorkerResources{Cpus: 4, Memory: "16GiB", Workloads: 1}
	report := worker.WorkerReport{
		Run:      1,
		Sequence: 1,
		Version:  "test", IsolationLevel: nil,
		Labels: worker.WorkerReportLabels{
			Os:           testOS,
			Architecture: testArch,
			Hypervisor:   testHypervisor,
		},
		Capacity:         size,
		Allocatable:      size,
		WorkloadOverhead: worker.WorkerOverhead{Memory: testOverhead},
		Conditions: []worker.WorkerReportCondition{
			{
				Type:   worker.WorkerReportConditionTypeReady,
				Status: worker.WorkerReportConditionStatusTrue, Reason: "",
			},
		},
		Instances: new([]worker.WorkerReportInstance{}),
		Complete:  new(true), Control: nil,
	}

	answer, err := client.ReportWorkerWithResponse(t.Context(), report)
	if err != nil {
		t.Fatal(workloadError(err))

		return missing
	}

	checkWorkloadResponse(t, answer.Body, answer.StatusCode(), http.StatusOK)

	if answer.JSON200 == nil {
		t.Fatal("missing worker report answer")

		return missing
	}

	offers := answer.JSON200.Reservations
	if offers == nil || len(*offers) != 1 || (*offers)[0].Instance != instanceID {
		t.Fatalf("invalid offer for instance %s", instanceID)

		return missing
	}

	return worker.InstanceClaimRequest{
		Run:         report.Run,
		Reservation: (*offers)[0].Reservation,
	}
}

func claimTestInstance(
	t *testing.T,
	client *worker.ClientWithResponses,
	instanceID string,
) worker.InstanceClaimRequest {
	t.Helper()

	var missing worker.InstanceClaimRequest

	claim := offerTestInstance(t, client, instanceID)

	claimed, err := client.ClaimInstanceWithResponse(t.Context(), instanceID, claim)
	if err != nil {
		t.Fatal(workloadError(err))

		return missing
	}

	checkWorkloadResponse(t, claimed.Body, claimed.StatusCode(), http.StatusOK)

	if claimed.JSON200 == nil || claimed.JSON200.Receipt == nil {
		t.Fatal("missing claim receipt")

		return missing
	}

	receipt := claimed.JSON200.Receipt
	if !slices.Equal(receipt.Command, []string{"printf", fixtureOutput}) ||
		receipt.LlmProfile == nil || *receipt.LlmProfile != fixtureProfile {
		t.Fatal("claim did not preserve the command and model profile")
	}

	checkInstanceInput(t, client, instanceID, claim)

	return claim
}

// reissued has the worker get a token for the instance.
func reissued(
	t *testing.T, member *joiner, instanceID string, claim worker.InstanceClaimRequest,
) string {
	t.Helper()

	given, err := member.wire().ReissueWorkloadInstanceTokenWithResponse(t.Context(),
		instanceID, worker.ReissueRequest{Run: claim.Run})
	if err != nil || given == nil || given.JSON200 == nil {
		t.Fatalf("reissue: %v", err)

		return "" // For the nil analyzer.
	}

	return string(given.JSON200.Token)
}

// checkInstanceToken has the worker get a token for the instance, and a supervisor
// get the workload's credential with it from the workload API.
func checkInstanceToken(
	t *testing.T, member *joiner, instanceID string, claim worker.InstanceClaimRequest,
) {
	t.Helper()

	token := reissued(t, member, instanceID, claim)

	client, err := workload.NewClientWithResponses(member.server.workloads,
		workload.WithHTTPClient(member.server.supervisor(member.token.bundle)),
		workload.WithRequestEditorFn(bearerHeader(token)))
	if err != nil || client == nil {
		t.Fatal(err)

		return
	}

	answer, err := client.GetInstanceCredentialsWithResponse(t.Context(), instanceID)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	wantForgeCredential(t, answer)
}

// wantForgeCredential fails unless the answer has the workload's one credential.
func wantForgeCredential(t *testing.T, answer *workload.GetInstanceCredentialsResponse) {
	t.Helper()

	if answer == nil || answer.JSON200 == nil || len(answer.JSON200.Credentials) != 1 {
		t.Fatal("expected one credential for the claimed instance")

		return
	}

	cred := answer.JSON200.Credentials[0]

	tokenMatches := string(cred.Token) == fixtureValue
	if cred.Kind != string(secrets.GitHubToken) || cred.Name != "forge" ||
		!tokenMatches || answer.HTTPResponse.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("unexpected credential or cache policy for the claimed instance")
	}
}

func sendTestOutput(
	t *testing.T,
	client *worker.ClientWithResponses,
	instanceID string,
	claim worker.InstanceClaimRequest,
	output string,
) int {
	t.Helper()

	offset := 0
	for _, part := range []string{output[:len(output)/2], output[len(output)/2:]} {
		uploaded, err := client.AppendInstanceOutputWithBodyWithResponse(t.Context(), instanceID,
			&worker.AppendInstanceOutputParams{
				Run: claim.Run, Reservation: claim.Reservation,
				Stream: worker.AppendInstanceOutputParamsStreamStdout, Offset: offset,
				Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(part))),
			}, "application/octet-stream", strings.NewReader(part))
		if err != nil {
			t.Fatal(workloadError(err))

			return offset
		}

		checkWorkloadResponse(t, uploaded.Body, uploaded.StatusCode(), http.StatusOK)

		offset += len(part)
		if uploaded.JSON200 == nil || uploaded.JSON200.NextOffset != offset ||
			uploaded.JSON200.Stop {
			t.Fatalf("unexpected output receipt at offset %d", offset)
		}
	}

	return offset
}

func finishTestInstance(
	t *testing.T,
	client *worker.ClientWithResponses,
	instanceID string,
	claim worker.InstanceClaimRequest,
	output string,
) {
	t.Helper()

	offset := sendTestOutput(t, client, instanceID, claim, output)
	at := time.Now().UTC().Format(time.RFC3339)
	result := worker.InstanceResult{
		ExitCode: new(0), StartedAt: &at, FinishedAt: &at,
		Reason: nil,
		Stdout: worker.InstanceStreamResult{Size: offset, Missing: false},
		Stderr: worker.InstanceStreamResult{Size: 0, Missing: false},
	}

	outcome, err := client.ReportInstanceOutcomeWithResponse(
		t.Context(),
		instanceID,
		worker.InstanceOutcomeReport{
			Run: claim.Run, Reservation: claim.Reservation, Result: result,
		},
	)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	checkWorkloadResponse(t, outcome.Body, outcome.StatusCode(), http.StatusOK)

	end, err := client.ConfirmInstanceEndWithResponse(
		t.Context(),
		instanceID,
		worker.InstanceEndReport{
			Run:            claim.Run,
			Reservation:    claim.Reservation,
			Result:         result,
			CreationMarker: true,
			PatchFailure:   nil,
		},
	)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	checkWorkloadResponse(t, end.Body, end.StatusCode(), http.StatusOK)
}

func checkFinishedWorkload(
	t *testing.T,
	client *workloads.ClientWithResponses,
	record workloads.Workload,
) {
	t.Helper()

	instance, err := client.GetWorkloadInstanceWithResponse(
		t.Context(),
		record.Id,
		record.FirstInstanceID,
	)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	checkWorkloadResponse(t, instance.Body, instance.StatusCode(), http.StatusOK)

	if got := instance.JSON200; got == nil || got.State != workloads.WorkloadInstanceStateEnded ||
		got.ExitCode == nil || *got.ExitCode != 0 || got.Stdout != workloads.WorkloadOutputStateComplete {
		t.Fatalf("unexpected ended instance: %+v", got)
	}

	output, err := client.ReadWorkloadOutputWithResponse(
		t.Context(),
		record.Id,
		record.FirstInstanceID,
		workloads.ReadWorkloadOutputParamsStreamStdout,
		&workloads.ReadWorkloadOutputParams{Offset: "0", Size: "1024"},
	)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	checkWorkloadResponse(t, output.Body, output.StatusCode(), http.StatusOK)

	if string(output.Body) != fixtureOutput {
		t.Fatalf("output %q, want %q", output.Body, fixtureOutput)
	}
}

func checkWorkloadShutdown(t *testing.T, server *testServer) {
	t.Helper()

	server.stop()

	if code := server.exit(); code != 0 {
		t.Fatalf("server exit %d", code)
	}

	if strings.Contains(server.log.String(), fixtureValue) {
		t.Error("server log contains the token")
	}

	data, err := os.OpenRoot(server.dir)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}
	defer func() { _ = data.Close() }()

	databaseFile, err := data.ReadFile("server.db")
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	if bytes.Contains(databaseFile, []byte(fixtureValue)) {
		t.Error("SQLite file contains the token")
	}
}
