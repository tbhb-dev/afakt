// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	temporalworker "go.temporal.io/sdk/worker"

	agentsapi "go.tbhb.dev/afakt/internal/httpapi/agents"
	workerapi "go.tbhb.dev/afakt/internal/httpapi/worker"
	agentserver "go.tbhb.dev/afakt/internal/modules/agents/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/audit/audittest"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
	"go.tbhb.dev/afakt/internal/platform/temporalserver"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/agents"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	patchVersion    = "patch-test"
	patchRepo       = "https://example.test/widgets.git"
	patchAnswer     = "ready\n"
	patchArch       = "amd64"
	patchOS         = "linux"
	patchHypervisor = "cloud-hypervisor"
)

type patchCase struct {
	name    string
	patch   *string
	failure *worker.InstanceEndReportPatchFailure
	outcome agents.AgentLaunchResultOutcome
	reason  string
}

func patchCases() []patchCase {
	succeeded, failed := agents.AgentLaunchResultOutcomeSucceeded, agents.AgentLaunchResultOutcomeFailed
	tooLarge := worker.InstanceEndReportPatchFailurePatchTooLarge
	return []patchCase{
		{"empty", new(""), nil, succeeded, ""},
		{"content", new("diff --git a/f b/f\r\n\x00\xff"), nil, succeeded, ""},
		{"too large", nil, &tooLarge, failed, "PatchTooLarge"},
		{"missing", nil, nil, failed, "PatchMissing"},
	}
}

// Both starts open the same database and object store. The worker only connects to
// the first server. The second server reads the results and patches from storage.
//
//nolint:paralleltest // Each start has to release the stores before the next one opens them.
func TestAgentLaunchPatch(t *testing.T) {
	folder := t.TempDir()
	image := vmimagetest.PrivateSite(t, patchArch)
	cases := patchCases()
	results := make([]agents.AgentLaunchResult, len(cases))

	imageDigest := image.Registry.Tagged(vmimagetest.PrivateRepo, "latest").Digest.String()

	var request agents.AgentLaunchRequest

	request.Harness, request.LlmProfile = "claude", "claude-code:patch"

	request.ImageDigest, request.Prompt = imageDigest, "say ready"
	request.Workspace = new(agents.WorkloadWorkspace)

	request.Workspace.Git.Repository = patchRepo

	t.Run("first start", func(t *testing.T) {
		client, module := openPatchServer(t, folder, image)
		work, workerID := patchWorker(t, module)
		report := newPatchReport()
		reportPatchWorker(t, work, &report)

		for index, test := range cases {
			t.Log(test.name)

			accepted := patchValue(client.SubmitAgentLaunchWithResponse(t.Context(), request))
			if accepted.JSON202 == nil || accepted.JSON202.LaunchID == "" {
				t.Fatalf("submit: %d %s", accepted.StatusCode(), accepted.Body)
			}

			runPatchCase(t, work, &report, test)

			launchID := accepted.JSON202.LaunchID
			got := awaitPatchResult(t, client, launchID)

			test.checkResult(t, launchID, workerID, got)

			checkDownload(t, client, test, launchID)

			results[index] = got
		}
	})

	if t.Failed() {
		return
	}

	t.Run("after restart", func(t *testing.T) {
		client, _ := openPatchServer(t, folder, image)
		for index, want := range results {
			t.Log(cases[index].name)

			got := awaitPatchResult(t, client, want.LaunchID)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("result changed: %+v, patch %+v, want %+v", got, got.Patch, want)
			}

			checkDownload(t, client, cases[index], got.LaunchID)
		}
	})
}

func (c patchCase) checkResult(t *testing.T, id, worker string, got agents.AgentLaunchResult) {
	t.Helper()

	want := agents.AgentLaunchResult{
		LaunchID: id, Worker: worker, WorkloadID: got.WorkloadID,
		Outcome: c.outcome, Reason: c.reason,
		ExitCode: new(0), Stdout: patchAnswer, Stderr: "", Message: nil, Patch: nil,
	}
	if c.patch != nil {
		size, hash := len(*c.patch), patchHash(*c.patch)
		want.Patch = &agents.AgentLaunchPatch{Size: size, Sha256: hash}
	}

	if got.WorkloadID == "" || !reflect.DeepEqual(got, want) {
		t.Fatalf("result %+v, patch %+v, want %+v", got, got.Patch, want)
	}
}

type patchProfiles struct{}

func (patchProfiles) Get(context.Context, string, models.Lookup) (models.View, error) {
	var view models.View

	view.State = models.StateReady

	return view, nil
}

type patchSignatures struct{}

func (patchSignatures) VerifyImage(context.Context, string, [][]byte, string) error { return nil }

type patchWorkloads struct{ *workserver.Module }

func (w patchWorkloads) CreateWorkload(
	ctx context.Context, request workloads.CreateWorkloadRequest, input []byte,
) (workloads.WorkloadRecord, error) {
	text := string(input)
	digest := "sha256:" + patchHash(text)
	stored, err := w.StoreInput(ctx, int64(len(text)), digest, strings.NewReader(text))
	if err != nil {
		return workloads.WorkloadRecord{}, err
	}

	request.Spec.Containers[0].StdinContent = &stored
	record, _, err := w.Module.CreateWorkload(ctx, request)

	return record, err
}

func openPatchServer(
	t *testing.T, folder string, image *vmimagetest.Private,
) (*agents.ClientWithResponses, *workserver.Module) {
	t.Helper()

	log := new(apitest.Log).Logger()
	database := patchValue(sqlite.Open(t.Context(), filepath.Join(folder, "server.db"),
		agentserver.Migrations(), workserver.Migrations()))
	t.Cleanup(func() { checkPatchError(t, database.Close()) })

	bus, err := nats.Start(filepath.Join(folder, "nats"))
	checkPatchError(t, err)
	t.Cleanup(bus.Stop)

	grants := secretstest.NewWorkloadGrants()
	grants.AddImageToken(projects.DefaultID, vmimagetest.PrivateToken)

	var deps workserver.Deps

	deps.DB = database.For("workloads")
	deps.DeploymentID, deps.Secrets = database.DeploymentID, grants

	deps.Signatures, deps.Registry = patchSignatures{}, image

	deps.CacheDir, deps.Audit = filepath.Join(folder, "images"), new(audittest.Logger)

	deps.Project, deps.Version, deps.Log = projects.DefaultID, patchVersion, log

	deps.ReportWait = func(workloads.Report) time.Duration { return 100 * time.Millisecond }

	work := patchValue(workserver.NewWithContent(t.Context(), bus, deps))

	history, err := temporalserver.Open(t.Context(), "", "", patchVersion, folder, log)
	checkPatchError(t, err)
	t.Cleanup(func() { checkPatchError(t, history.Stop()) })

	module := patchValue(agentserver.New(agentserver.Deps{
		DB: database.For("agents"), Temporal: history.Client, TaskQueue: patchVersion,
		Profiles: patchProfiles{}, Workloads: patchWorkloads{work},
		ProjectID: projects.DefaultID, Log: log,
	}))

	var options temporalworker.Options

	runner := temporalworker.New(history.Client, patchVersion, options)
	module.RegisterTemporal(runner)
	checkPatchError(t, runner.Start())
	t.Cleanup(runner.Stop)

	mux := http.NewServeMux()
	patchValue(agentsapi.New(agentsapi.Deps{Log: log, Launches: module})).RegisterHTTP(mux)
	link := apitest.Serve(t, log, mux, httpserver.Options{})
	client := patchValue(agents.NewClientWithResponses(link.URL(), agents.WithHTTPClient(link)))

	return client, work
}

type patchIdentity struct {
	workerapi.Proofs
	workerapi.Records

	domain spiffe.TrustDomain
	issued *x509.Certificate
	lookup func(context.Context, string) (workloads.WorkerRecord, error)
}

func (p patchIdentity) Certificate(
	_ context.Context, chain []*x509.Certificate, now time.Time,
) (string, error) {
	var state tls.ConnectionState

	state.PeerCertificates = chain

	identity, err := spiffe.WorkerAtRequest(&state, p.domain, now)
	if err == nil && !p.issued.Equal(chain[0]) {
		err = workerapi.ErrProofRefused
	}

	return identity.Part(), err
}

func (p patchIdentity) Worker(ctx context.Context, id string) (workloads.WorkerRecord, error) {
	return p.lookup(ctx, id)
}

func patchWorker(t *testing.T, work *workserver.Module) (*worker.ClientWithResponses, string) {
	t.Helper()

	ctx := t.Context()
	token, err := work.Joins().CreateToken(ctx, "uid:test")
	checkPatchError(t, err)
	_, key := spiffetest.NewKey(t)
	member, err := work.Joins().Join(ctx, workloads.Join{
		TokenID: token.ID, LastingKey: key, Name: "patch-worker", Version: patchVersion,
		OS: patchOS, Architecture: patchArch, Hypervisor: patchHypervisor,
	}, "127.0.0.1")
	checkPatchError(t, err)
	authority := spiffetest.NewAuthority(t, "patch.example.test")
	cert := authority.Worker(t, member.ID)
	trust := authority.Trust(t)

	var identity patchIdentity

	identity.domain, identity.issued, identity.lookup = authority.Domain, cert.Leaf, work.Joins().Worker

	logs, output := io.Pipe()
	log := slog.New(slog.NewJSONHandler(output, nil))
	handler := patchValue(workerapi.NewHandler(workerapi.Deps{
		Workloads: work, Patches: work, Log: log,
		Join: &workerapi.Join{
			Records:   identity,
			Proofs:    identity,
			Authority: new(struct{ workerapi.Authority }), Audit: new(struct{ workerapi.Audit }),
			Instances: work.Claims(), WorkloadAPIOrigin: "https://workloads.example.test",
			VouchClock: time.Now, Now: time.Now, Version: patchVersion,
		},
	}))

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)
	server := httpserver.New(log, mux, httpserver.Options{
		Addresses: []string{"127.0.0.1:0"}, Caller: handler.Caller, BodyLimits: workerapi.Limits(),
		TLS:     spiffe.WorkerAPIConfig(trust, spiffetest.Source(authority.Server(t))),
		Streams: []string{workerapi.ReportRoute},
	})

	checkPatchError(t, server.Start(ctx))

	done := make(chan error, 1)
	go func() {
		done <- server.Run(ctx)

		_ = output.Close()
	}()

	t.Cleanup(func() { checkPatchError(t, <-done) })

	entry, _, err := testutil.AwaitTCP(logs)
	checkPatchError(t, err)

	var config sdk.Config

	config.Address, config.Timeout = "https://"+entry.Address, 20*time.Second
	config.TLS = spiffe.ClientConfig(trust, spiffetest.Source(cert))

	return patchValue(worker.New(config)), member.ID
}

func newPatchReport() worker.WorkerReport {
	resources := worker.WorkerResources{Cpus: 8, Memory: "16GiB", Workloads: 1}

	var ready worker.WorkerReportCondition

	ready.Type, ready.Status = worker.WorkerReportConditionTypeReady, worker.WorkerReportConditionStatusTrue

	var report worker.WorkerReport

	report.Run, report.Version, report.Capacity, report.Allocatable = 1, patchVersion, resources, resources

	report.Labels.Os, report.Labels.Architecture, report.Labels.Hypervisor = patchOS, patchArch, patchHypervisor

	report.WorkloadOverhead.Memory = "1GiB"

	report.Conditions = []worker.WorkerReportCondition{ready}

	report.Instances, report.Complete = new([]worker.WorkerReportInstance{}), new(true)

	return report
}

func reportPatchWorker(
	t *testing.T, client *worker.ClientWithResponses, report *worker.WorkerReport,
) []worker.WorkerReservation {
	t.Helper()

	report.Sequence++

	got := patchValue(client.ReportWorkerWithResponse(t.Context(), *report))
	if got.JSON200 == nil {
		t.Fatalf("worker report: %d %s", got.StatusCode(), got.Body)
	}

	if got.JSON200.Reservations == nil {
		return nil
	}

	return *got.JSON200.Reservations
}

func runPatchCase(
	t *testing.T, client *worker.ClientWithResponses, report *worker.WorkerReport, test patchCase,
) {
	t.Helper()

	var offers []worker.WorkerReservation

	deadline := time.Now().Add(time.Minute)
	for len(offers) == 0 && time.Now().Before(deadline) {
		offers = reportPatchWorker(t, client, report)
	}

	if len(offers) != 1 {
		t.Fatalf("expected one reservation, got %v", offers)

		return
	}

	ctx, instance := t.Context(), offers[0].Instance
	claim := worker.InstanceClaimRequest{Run: report.Run, Reservation: offers[0].Reservation}
	got := patchValue(client.ClaimInstanceWithResponse(ctx, instance, claim))

	if got.JSON200 == nil || got.JSON200.Receipt == nil {
		t.Fatalf("claim: %d %s", got.StatusCode(), got.Body)
	}

	var part worker.AppendInstanceOutputParams

	part.Run, part.Reservation, part.Stream = claim.Run, claim.Reservation, worker.AppendInstanceOutputParamsStreamStdout

	part.Digest = "sha256:" + patchHash(patchAnswer)

	output := patchValue(client.AppendInstanceOutputWithBodyWithResponse(ctx, instance,
		&part, "application/octet-stream", strings.NewReader(patchAnswer)))

	if output.JSON200 == nil || output.JSON200.NextOffset != len(patchAnswer) {
		t.Fatalf("send output: %d %s", output.StatusCode(), output.Body)
	}

	if test.patch != nil {
		var params worker.StoreInstancePatchParams

		params.Run, params.Reservation = claim.Run, claim.Reservation

		params.Digest = "sha256:" + patchHash(*test.patch)

		stored := patchValue(client.StoreInstancePatchWithBodyWithResponse(ctx, instance,
			&params, "application/octet-stream", strings.NewReader(*test.patch)))

		if stored.StatusCode() != http.StatusOK {
			t.Fatalf("store patch: %d %s", stored.StatusCode(), stored.Body)
		}
	}

	finishPatch(t, client, instance, claim, test.failure)
}

func finishPatch(t *testing.T, client *worker.ClientWithResponses, instance string,
	claim worker.InstanceClaimRequest, failure *worker.InstanceEndReportPatchFailure,
) {
	t.Helper()

	ctx := t.Context()

	stamp := time.Now().UTC().Format(time.RFC3339)

	var end worker.InstanceEndReport

	end.Run, end.Reservation, end.CreationMarker = claim.Run, claim.Reservation, true

	end.Result.ExitCode, end.Result.StartedAt, end.Result.FinishedAt = new(0), &stamp, &stamp

	end.Result.Stdout.Size = len(patchAnswer)

	end.PatchFailure = failure
	for range 2 {
		ended := patchValue(client.ConfirmInstanceEndWithResponse(ctx, instance, end))
		if ended.StatusCode() != http.StatusOK {
			t.Fatalf("confirm end: %d %s", ended.StatusCode(), ended.Body)
		}
	}
}

func awaitPatchResult(
	t *testing.T, client *agents.ClientWithResponses, launchID string,
) agents.AgentLaunchResult {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	for {
		got := patchValue(client.GetAgentLaunchResultWithResponse(ctx, launchID))
		if got.JSON200 != nil {
			return *got.JSON200
		}

		if got.JSON202 == nil {
			t.Fatalf("result: %d %s", got.StatusCode(), got.Body)
		}

		time.Sleep(100 * time.Millisecond)
	}
}

func checkDownload(t *testing.T, api *agents.ClientWithResponses, test patchCase, launch string) {
	t.Helper()

	got, err := api.GetAgentLaunchPatchWithResponse(t.Context(), launch)
	if test.patch == nil {
		problem, ok := errors.AsType[*sdk.Error](err)
		if !ok || problem.Status != http.StatusNotFound || problem.Problem.Code != "PatchMissing" ||
			!strings.Contains(problem.Problem.Detail, test.reason) {
			t.Fatalf("download: want PatchMissing with %s, got %v", test.reason, err)
		}

		return
	}

	if err != nil || got.Headers200 == nil ||
		got.Headers200.ContentLength != int64(len(*test.patch)) || string(got.Body) != *test.patch {
		t.Fatalf("download: %v, response %+v", err, got)
	}
}

func patchHash(value string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(value))) }

func patchValue[T any](value *T, err error) *T {
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return value
}

func checkPatchError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
