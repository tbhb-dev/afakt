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
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workload"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	fixtureValue   = "ghp_workload_integration_fixture" // Made up.
	fixtureSecret  = "smoke-github"
	fixtureWorker  = "worker_01kc000000e008000000000004"
	fixtureOutput  = "hello world\n"
	fixtureProfile = "claude-code:primary"
)

// Store the fixture over the same Unix listener through a test route that skips no
// part of the real secrets module.
func workloadTestModules() moduleSet {
	mods := defaultModules()
	mods.register = func(deps moduleDeps) (moduleHooks, error) {
		module, hooks, err := wireModules(deps)
		if err != nil {
			return moduleHooks{}, err
		}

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

		return hooks, nil
	}

	return mods
}

func workloadSocket(path string) sdk.Config {
	return sdk.Config{
		Address: "",
		Socket:  path,
		CheckPeer: func(conn *net.UnixConn) error {
			return sockets.CheckPeer(conn, os.Geteuid(), sockets.Peer)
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
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()
	apiSocket, linkSocket := filepath.Join(dir, apiSocketFile), filepath.Join(dir, linkSocketFile)
	args := []string{"--data-dir=" + dir, "--secrets-key-file=" + writeTestKeyFile(t, dir)}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	logs, done := startServerWithLogs(ctx, t, args, workloadTestModules())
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

	work, err := worker.New(workloadSocket(linkSocket))
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	supervisor, err := workload.NewFromConfig(workloadSocket(linkSocket))
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	record := createTestWorkload(t, people)
	claim := claimTestInstance(t, work, record.FirstInstanceID)
	checkInstanceToken(t, supervisor, record.FirstInstanceID, claim)
	finishTestInstance(t, work, record.FirstInstanceID, claim)
	checkFinishedWorkload(t, people, record)
	cancel()
	checkWorkloadShutdown(t, done, logs, dir)

	restart, stop := context.WithCancel(t.Context())
	defer stop()

	logs, done = startServerWithLogs(restart, t, args, defaultModules())
	checkFinishedWorkload(t, people, record)
	stop()
	checkWorkloadShutdown(t, done, logs, dir)
}

// A worker ends an instance whose boots have all failed with that reason, without
// a marker. The server takes it, and the instance has failed.
func TestServerTakesTheEndOfAFailedBoot(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()
	apiSocket, linkSocket := filepath.Join(dir, apiSocketFile), filepath.Join(dir, linkSocketFile)
	args := []string{"--data-dir=" + dir, "--secrets-key-file=" + writeTestKeyFile(t, dir)}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	logs, done := startServerWithLogs(ctx, t, args, workloadTestModules())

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

	work, err := worker.New(workloadSocket(linkSocket))
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	record := createTestWorkload(t, people)
	claim := claimTestInstance(t, work, record.FirstInstanceID)
	endFailedBoot(t, work, record.FirstInstanceID, claim)
	checkFailedBoot(t, people, record)
	cancel()
	checkWorkloadShutdown(t, done, logs, dir)
}

func endFailedBoot(
	t *testing.T,
	client *worker.ClientWithResponses,
	instanceID string,
	claim worker.InstanceClaimRequest,
) {
	t.Helper()

	var result worker.InstanceResult

	result.Reason = new("BootFailed")

	end, err := client.ConfirmInstanceEndWithResponse(t.Context(), instanceID,
		worker.InstanceEndReport{
			Id: claim.Id, Run: claim.Run, Reservation: claim.Reservation,
			Result: result, CreationMarker: false,
		})
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	checkWorkloadResponse(t, end.Body, end.StatusCode(), http.StatusOK)
}

func checkFailedBoot(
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

	got := instance.JSON200
	if got == nil || got.State != workloads.WorkloadInstanceStateEnded || got.Outcome == nil ||
		*got.Outcome != workloads.WorkloadInstanceOutcomeFailed || got.ExitCode != nil ||
		got.Reason == nil || *got.Reason != "BootFailed" {
		t.Fatalf("unexpected instance after a failed boot: %s", instance.Body)
	}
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

		uid := os.Geteuid()
		same := sockets.CheckPeer(socket, uid, sockets.Peer)
		different := sockets.CheckPeer(socket, uid+1, sockets.Peer)
		_ = conn.Close()

		if same != nil || !errors.Is(different, os.ErrPermission) {
			t.Fatalf(
				"socket peer check for %s: same user %v, different user %v",
				path,
				same,
				different,
			)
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
		Id: claim.Id, Run: claim.Run, Reservation: claim.Reservation,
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
		Resources: workloads.WorkloadResources{Vcpus: 2, Memory: "8GiB"},
		Containers: []workloads.WorkloadContainer{{
			Name: "main", Image: "alpine@sha256:" + strings.Repeat("1", 64),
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
			},
		}),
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
		Id:       fixtureWorker,
		Name:     "stand-in",
		Run:      1,
		Sequence: 1,
		Version:  "test",
		Labels: worker.WorkerReportLabels{
			Os:           "linux",
			Architecture: "amd64",
			Hypervisor:   "cloud-hypervisor",
		},
		Capacity:         size,
		Allocatable:      size,
		WorkloadOverhead: worker.WorkerOverhead{Memory: "512MiB"},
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
		Id:          report.Id,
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

func checkStaleReservation(
	t *testing.T,
	client *workload.ClientWithResponses,
	instanceID string,
	claim worker.InstanceClaimRequest,
) {
	t.Helper()

	params := workload.GetInstanceCredentialsParams{
		Id:          claim.Id,
		Run:         claim.Run,
		Reservation: claim.Reservation + 1,
	}
	_, err := client.GetInstanceCredentialsWithResponse(t.Context(), instanceID, &params)

	refused, ok := errors.AsType[*sdk.Error](err)
	if !ok || refused == nil || refused.Problem.Code != "CredentialsNotAccepted" {
		t.Fatal("expected a credentials refusal for the stale reservation")

		return
	}

	checkWorkloadResponse(t, refused.Body, refused.Status, http.StatusConflict)
}

func checkInstanceToken(
	t *testing.T,
	client *workload.ClientWithResponses,
	instanceID string,
	claim worker.InstanceClaimRequest,
) {
	t.Helper()

	checkStaleReservation(t, client, instanceID, claim)

	params := workload.GetInstanceCredentialsParams{
		Id: claim.Id, Run: claim.Run, Reservation: claim.Reservation,
	}

	answer, err := client.GetInstanceCredentialsWithResponse(t.Context(), instanceID, &params)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	if answer.JSON200 == nil || len(answer.JSON200.Credentials) != 1 {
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
) int {
	t.Helper()

	offset := 0
	for _, part := range []string{"hello ", "world\n"} {
		uploaded, err := client.AppendInstanceOutputWithBodyWithResponse(t.Context(), instanceID,
			&worker.AppendInstanceOutputParams{
				Id: claim.Id, Run: claim.Run, Reservation: claim.Reservation,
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
) {
	t.Helper()

	offset := sendTestOutput(t, client, instanceID, claim)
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
			Id: claim.Id, Run: claim.Run, Reservation: claim.Reservation, Result: result,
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
			Id:             claim.Id,
			Run:            claim.Run,
			Reservation:    claim.Reservation,
			Result:         result,
			CreationMarker: true,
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

func checkWorkloadShutdown(t *testing.T, done <-chan int, logs func() string, dir string) {
	t.Helper()

	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("server exit %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not stop")
	}

	if strings.Contains(logs(), fixtureValue) {
		t.Error("server log contains the token")
	}

	data, err := os.OpenRoot(dir)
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
