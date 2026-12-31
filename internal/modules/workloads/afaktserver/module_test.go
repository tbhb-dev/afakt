// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	workerhttp "go.tbhb.dev/afakt/internal/httpapi/worker"
	workloadshttp "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib"
	"go.tbhb.dev/afakt/internal/modules/audit/audittest"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	workloadsmodule "go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/common"
	"go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	testVersion    = "test"
	invalidRequest = "InvalidRequest"
	project        = "project_01kc000000e008000000000001"
	mainContainer  = "main"
	jobType        = "job"
	desktop        = "desktop"
	testArch       = "amd64"
	image          = "example.test/tools@sha256:" +
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	// answerNow is less than a report's hold, so only a report that something
	// woke answers within it.
	answerNow = 8 * time.Second
)

// objects is an object store in memory.
type objects map[string][]byte

func (o objects) Put(_ context.Context, name string, data []byte) (string, error) {
	o[name] = bytes.Clone(data)

	return "1", nil
}

func (o objects) Get(_ context.Context, name, _ string, _ int64) ([]byte, error) {
	return o[name], nil
}

func (objects) Remove(context.Context, string, string) error { return nil }

func (objects) RemoveLeftovers(context.Context, string, time.Time, app.Recorded) error {
	return nil
}

// signatures is a check of signatures that answers each image with its error.
type signatures struct{ err error }

func (s signatures) VerifyImage(context.Context, string, [][]byte, string) error { return s.err }

// noSignatures is a check that no test here reaches.
func noSignatures() signatures { return signatures{err: afaktdistrib.ErrSignature} }

// records answers what the handler asks of a proven worker. The test's server knows
// its caller by itself, so nothing here joins or proves anything over HTTP.
type records struct {
	workerhttp.Records

	joins *app.AuditedJoins
}

func (r records) Worker(ctx context.Context, id string) (workloadsmodule.WorkerRecord, error) {
	return r.joins.Worker(ctx, id)
}

// join joins a stand-in worker of this name, and returns its ID.
func join(t *testing.T, joins *app.AuditedJoins, name string) string {
	t.Helper()

	token, err := joins.CreateToken(t.Context(), "uid:test")
	if err != nil {
		panic(err)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}

	joined, err := joins.Join(t.Context(), workloadsmodule.Join{
		TokenID: token.ID, LastingKey: key.Public(), Name: name, Version: testVersion,
		OS: "linux", Architecture: testArch, Hypervisor: "cloud-hypervisor",
	}, "127.0.0.1")
	if err != nil {
		panic(err)
	}

	return joined.ID
}

// workerRoutes is the worker API of a server that names its caller by itself.
func workerRoutes(module *afaktserver.Module, log *slog.Logger) *workerhttp.Handler {
	handler, err := workerhttp.NewHandler(workerhttp.Deps{
		Workloads: module, Log: log,
		Join: &workerhttp.Join{
			Records:           records{Records: nil, joins: module.Joins()},
			Authority:         struct{ workerhttp.Authority }{Authority: nil},
			Proofs:            struct{ workerhttp.Proofs }{Proofs: nil},
			Audit:             struct{ workerhttp.Audit }{Audit: nil},
			Instances:         struct{ workerhttp.Instances }{Instances: nil},
			WorkloadAPIOrigin: "https://server.example.test",
			VouchClock:        time.Now,
			Now:               time.Now,
			Version:           testVersion,
		},
	})
	if err != nil {
		panic(err)
	}

	return handler
}

// server is the module behind its two sockets, with a client of each.
type server struct {
	people *workloads.ClientWithResponses
	worker *worker.ClientWithResponses
	// id is the worker's, from its join.
	id string
	// raw sends a request on the API socket as it is.
	raw *sdk.Client
	// stop ends the module's Run, and waits for it.
	stop     func()
	sequence int
	// control is what the next report repeats, or nil.
	control *int
}

func start(t *testing.T) *server {
	t.Helper()

	if !filepath.IsAbs("/tmp") {
		t.Skip("the server's sockets here are Unix paths under /tmp")
	}

	log := slog.New(slog.DiscardHandler)
	module, stop := run(t, log, secretstest.NewWorkloadGrants(), t.TempDir(), noSignatures(), nil)

	workerID := join(t, module.Joins(), "stand-in")
	forWorkers := workerRoutes(module, log)

	forPeople, err := workloadshttp.New(workloadshttp.Deps{Workloads: module, Log: log})
	if err != nil {
		panic(err)
	}

	// The worker's calls have a socket of their own, whose server names the caller,
	// and the others are on the API socket.
	workerMux, apiMux := http.NewServeMux(), http.NewServeMux()
	forWorkers.RegisterHTTP(workerMux)
	forPeople.RegisterHTTP(apiMux)

	asWorker := func(request *http.Request) (httpserver.Caller, error) {
		caller, err := httpserver.SocketUser(request)
		caller.ID = workerID

		return caller, err
	}
	link := serve(t, log, workerMux, "worker-api.sock", asWorker, workerhttp.ReportRoute)
	srv := connect(t, link, serve(t, log, apiMux, "afakt.sock", nil))
	srv.stop, srv.id = stop, workerID

	return srv
}

// run starts the module on a database of its own, and returns how to stop it.
func run(
	t *testing.T, log *slog.Logger, grants secrets.WorkloadGrants, cache string,
	signed afaktdistrib.ImageSignatures, registry http.RoundTripper,
) (*afaktserver.Module, func()) {
	t.Helper()

	opened, err := sqlite.Open(
		t.Context(), filepath.Join(t.TempDir(), "server.db"), afaktserver.Migrations(),
	)
	if err != nil {
		panic(err)
	}

	t.Cleanup(func() { _ = opened.Close() })

	module, err := afaktserver.New(afaktserver.Deps{
		DB: opened.For("workloads"), DeploymentID: opened.DeploymentID, Secrets: grants,
		Content: objects{}, Signatures: signed, CacheDir: cache, Registry: registry,
		Project: project, Version: testVersion, Log: log,
		Audit: new(audittest.Logger),
	})
	if err != nil {
		panic(err)
	}

	running, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)

	go func() { ended <- module.Run(running) }()

	stop := func() {
		cancel()

		err := <-ended
		ended <- err

		if err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(stop)

	return module, stop
}

// connect returns a client of each socket.
func connect(t *testing.T, link, api sdk.Config) *server {
	t.Helper()

	workerClient, err := worker.New(link)
	if err != nil {
		panic(err)
	}

	raw, err := sdk.New(api)
	if err != nil {
		panic(err)
	}

	people, err := workloads.NewClientWithResponses(raw.URL(), workloads.WithHTTPClient(raw))
	if err != nil {
		panic(err)
	}

	return &server{
		people:   people,
		worker:   workerClient,
		id:       "",
		raw:      raw,
		stop:     nil,
		sequence: 0,
		control:  nil,
	}
}

// shortFolder is a folder for a socket, whose path has a short limit that a
// test's own folder is over.
func shortFolder() (string, error) { return os.MkdirTemp("/tmp", "wl") }

// serve serves mux on a Unix socket to this user, and returns how to reach it.
func serve(
	t *testing.T, log *slog.Logger, mux *http.ServeMux, name string,
	caller func(*http.Request) (httpserver.Caller, error), streams ...string,
) sdk.Config {
	t.Helper()

	folder, err := shortFolder()
	if err != nil {
		panic(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	socket := filepath.Join(folder, name)
	served := httpserver.New(log, mux, httpserver.Options{
		Socket: socket, Runtime: folder, Streams: streams, Uncounted: streams, Caller: caller,
	})
	check(t, served.Start(t.Context()))

	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)

	go func() { ended <- served.Run(ctx) }()

	t.Cleanup(func() {
		cancel()
		check(t, <-ended)
	})

	return sdk.Config{
		Address: "", Socket: socket, CheckPeer: func(*net.UnixConn) error { return nil },
		Timeout: 30 * time.Second, MaxAnswer: 0,
	}
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		panic(err)
	}
}

// code is the code of the server's problem, or "" for another error.
func code(err error) string {
	refused, ok := errors.AsType[*sdk.Error](err)
	if !ok {
		return ""
	}

	return refused.Problem.Code
}

// report is one report of the stand-in worker, with room for a workload.
func (srv *server) report(ctx context.Context, instances ...worker.WorkerReportInstance) (
	*worker.ReportWorkerResponse, error,
) {
	srv.sequence++

	instances = append([]worker.WorkerReportInstance{}, instances...) // An array, never null.
	size := worker.WorkerResources{Cpus: 4, Memory: "16GiB", Workloads: 1}
	complete := true

	return srv.worker.ReportWorkerWithResponse(ctx, worker.WorkerReport{
		Run: 1, Sequence: srv.sequence, Version: testVersion,
		IsolationLevel: nil,
		Labels: worker.WorkerReportLabels{
			Os: linux, Architecture: runtime.GOARCH, Hypervisor: "cloud-hypervisor",
		},
		Capacity: size, Allocatable: size,
		WorkloadOverhead: worker.WorkerOverhead{Memory: "512MiB"},
		Conditions: []worker.WorkerReportCondition{{
			Type:   worker.WorkerReportConditionTypeReady,
			Status: worker.WorkerReportConditionStatusTrue, Reason: "",
		}},
		Instances: &instances, Complete: &complete, Control: srv.control,
	})
}

func spec() workloads.WorkloadSpec {
	return workloads.WorkloadSpec{
		Type:      workloads.WorkloadSpecTypeJob,
		Resources: workloads.WorkloadResources{Vcpus: 2, Memory: "8GiB"},
		Containers: []workloads.WorkloadContainer{{
			Name: mainContainer, Image: image, Command: []string{"claude", "--print", "hello"},
			StdinContent: nil,
		}},
		LlmProfile: new("claude-code:primary"),
		Credentials: new([]workloads.WorkloadCredential{{
			Name:                      "forge",
			GithubPersonalAccessToken: workloads.GitHubPersonalAccessToken{SecretName: "demo"},
			Placeholder:               nil,
		}}),
		Workspace: nil,
	}
}

func (srv *server) create(t *testing.T) *workloads.Workload {
	t.Helper()

	created, err := srv.people.CreateWorkloadWithResponse(t.Context(), spec())
	if err != nil {
		panic(err)
	}

	workload := created.JSON201
	if workload == nil || created.Headers201 == nil || created.Headers201.Location !=
		"/api/v1/workloads/"+strings.TrimPrefix(workload.Id, "workload_") {
		t.Fatalf("created %+v, %+v", created.JSON201, created.Headers201)
	}

	return workload
}

func (srv *server) viewInstance(
	t *testing.T,
	workload *workloads.Workload,
) workloads.WorkloadInstance {
	t.Helper()

	got, err := srv.people.GetWorkloadInstanceWithResponse(
		t.Context(),
		workload.Id,
		workload.FirstInstanceID,
	)
	if err != nil {
		panic(err)
	}

	return *got.JSON200
}

// claimed creates a workload, takes its reservation and claims it.
func (srv *server) claimed(t *testing.T) (*workloads.Workload, worker.InstanceClaimRequest) {
	t.Helper()

	workload := srv.create(t)
	claim := srv.offered(t, workload)
	srv.claim(t, workload.FirstInstanceID, claim)

	return workload, claim
}

func result() worker.InstanceResult {
	at := "2026-12-30T12:00:00Z"

	return worker.InstanceResult{
		ExitCode: new(0), Reason: nil, StartedAt: &at, FinishedAt: &at,
		Stdout: worker.InstanceStreamResult{Size: 6, Missing: false},
		Stderr: worker.InstanceStreamResult{Size: 0, Missing: false},
	}
}

func (srv *server) output(
	ctx context.Context, instanceID string, claim worker.InstanceClaimRequest, text string,
) (*worker.AppendInstanceOutputResponse, error) {
	sum := sha256.Sum256([]byte(text))

	return srv.worker.AppendInstanceOutputWithBodyWithResponse(
		ctx,
		instanceID,
		&worker.AppendInstanceOutputParams{
			Run: claim.Run, Reservation: claim.Reservation,
			Stream: worker.AppendInstanceOutputParamsStreamStdout, Offset: 0,
			Digest: "sha256:" + hex.EncodeToString(sum[:]),
		},
		"application/octet-stream",
		strings.NewReader(text),
	)
}

// TestWholeInstance takes one instance over HTTP from its creation to its view, with a
// stand-in worker and a real store.
func TestWholeInstance(t *testing.T) {
	t.Parallel()

	srv := start(t)

	workload := srv.create(t)
	if workload.State != workloads.WorkloadStateWaiting || workload.Spec.LlmProfile == nil ||
		workload.Spec.Credentials == nil || len(*workload.Spec.Credentials) != 1 {
		t.Fatalf("created %+v", workload)
	}

	claim := srv.offered(t, workload)
	srv.prepare(t, workload, claim)
	srv.refuseOthers(t, workload, claim)

	instanceID := workload.FirstInstanceID
	receipt := srv.claim(t, instanceID, claim)

	again := srv.claim(t, instanceID, claim)
	if again.Control != receipt.Control || again.ClaimedAt != receipt.ClaimedAt {
		t.Errorf("a repeated claim got %+v, not %+v", again, receipt)
	}

	checkExpiry(t, receipt, again)

	srv.finish(t, instanceID, claim)
	srv.viewEnd(t, workload)
}

// Safety: a claimed workload ends a day after its first claim, and a repeated
// claim doesn't move that.
func checkExpiry(t *testing.T, first, again *worker.InstanceClaimReceipt) {
	t.Helper()

	if first.ExpiresAt == nil || again.ExpiresAt == nil || *again.ExpiresAt != *first.ExpiresAt {
		t.Fatalf("expiry of %+v, then of %+v", first, again)
	}

	claimed, claimedErr := time.Parse(time.RFC3339Nano, first.ClaimedAt)
	expires, expiresErr := time.Parse(time.RFC3339Nano, *first.ExpiresAt)

	if errors.Join(claimedErr, expiresErr) != nil || expires.Sub(claimed) != 24*time.Hour {
		t.Errorf("claimed at %s, expires at %s", first.ClaimedAt, *first.ExpiresAt)
	}
}

// offered reports, and returns the claim of the reservation of workload's instance.
func (srv *server) offered(t *testing.T, workload *workloads.Workload) worker.InstanceClaimRequest {
	t.Helper()

	answer, err := srv.report(t.Context())
	if err != nil {
		panic(err)
	}

	offers := answer.JSON200.Reservations
	if offers == nil || len(*offers) != 1 || (*offers)[0].Instance != workload.FirstInstanceID {
		t.Fatalf("reservations %+v for %s", offers, workload.FirstInstanceID)

		return worker.InstanceClaimRequest{Run: 0, Reservation: 0} // For the nil analyzer.
	}

	return worker.InstanceClaimRequest{Run: 1, Reservation: (*offers)[0].Reservation}
}

func (srv *server) prepare(
	t *testing.T, workload *workloads.Workload, claim worker.InstanceClaimRequest,
) {
	t.Helper()

	prepared, err := srv.worker.GetInstancePreparationWithResponse(
		t.Context(),
		workload.FirstInstanceID,
		&worker.GetInstancePreparationParams{Run: 1, Reservation: claim.Reservation},
	)
	if err != nil {
		panic(err)
	}

	if needs := prepared.JSON200; needs.Image != image || needs.WorkloadID != workload.Id ||
		needs.Resources.Vcpus != 2 || len(needs.Disks) != 2 || needs.Disks[0].Size != "32GiB" {
		t.Fatalf("preparation %+v", needs)
	}
}

// Safety: only the run and the reservation of the offer can claim.
func (srv *server) refuseOthers(
	t *testing.T, workload *workloads.Workload, claim worker.InstanceClaimRequest,
) {
	t.Helper()

	for name, other := range map[string]worker.InstanceClaimRequest{
		"another run":         {Run: 2, Reservation: claim.Reservation},
		"another reservation": {Run: 1, Reservation: claim.Reservation + 1},
	} {
		_, err := srv.worker.ClaimInstanceWithResponse(t.Context(), workload.FirstInstanceID, other)
		if code(err) != "ClaimNotAccepted" {
			t.Errorf("claim of %s: %v", name, err)
		}
	}

	if got := srv.viewInstance(t, workload); got.State != workloads.WorkloadInstanceStateReserved {
		t.Errorf("after refused claims, the instance is %s", got.State)
	}
}

func (srv *server) claim(
	t *testing.T, instanceID string, claim worker.InstanceClaimRequest,
) *worker.InstanceClaimReceipt {
	t.Helper()

	got, err := srv.worker.ClaimInstanceWithResponse(t.Context(), instanceID, claim)
	if err != nil {
		panic(err)
	}

	receipt := got.JSON200.Receipt
	if receipt == nil || receipt.Command[0] != "claude" || receipt.LlmProfile == nil {
		t.Fatalf("claim %+v", got.JSON200)
	}

	return receipt
}

// finish sends the output, the outcome and the end of a claimed instance, and each
// also from another run, which is refused.
func (srv *server) finish(t *testing.T, instanceID string, claim worker.InstanceClaimRequest) {
	t.Helper()

	ctx := t.Context()
	stale := claim
	stale.Run++

	_, err := srv.output(ctx, instanceID, stale, "stale\n")
	if code(err) != "OutputNotAccepted" {
		t.Errorf("output of another run: %v", err)
	}

	sent, err := srv.output(ctx, instanceID, claim, "hello\n")
	if err != nil {
		panic(err)
	}

	if sent.JSON200.NextOffset != 6 || sent.JSON200.Stop {
		t.Fatalf("output %+v", sent.JSON200)
	}

	outcome := worker.InstanceOutcomeReport{
		Run: stale.Run, Reservation: claim.Reservation, Result: result(),
	}

	_, err = srv.worker.ReportInstanceOutcomeWithResponse(ctx, instanceID, outcome)
	if code(err) != "OutcomeNotAccepted" {
		t.Errorf("outcome of another run: %v", err)
	}

	outcome.Run = claim.Run

	_, err = srv.worker.ReportInstanceOutcomeWithResponse(ctx, instanceID, outcome)
	if err != nil {
		panic(err)
	}

	end := worker.InstanceEndReport{
		Run: claim.Run, Reservation: claim.Reservation + 1, Result: result(),
		CreationMarker: true,
	}

	_, err = srv.worker.ConfirmInstanceEndWithResponse(ctx, instanceID, end)
	if code(err) != "EndNotAccepted" {
		t.Errorf("end of another reservation: %v", err)
	}

	end.Reservation = claim.Reservation

	_, err = srv.worker.ConfirmInstanceEndWithResponse(ctx, instanceID, end)
	if err != nil {
		panic(err)
	}
}

func (srv *server) viewEnd(t *testing.T, workload *workloads.Workload) {
	t.Helper()

	got := srv.viewInstance(t, workload)
	if got.State != workloads.WorkloadInstanceStateEnded || got.ExitCode == nil ||
		*got.ExitCode != 0 ||
		got.Outcome == nil ||
		*got.Outcome != workloads.WorkloadInstanceOutcomeSucceeded ||
		got.Stdout != workloads.WorkloadOutputStateComplete ||
		got.Stderr != workloads.WorkloadOutputStateEmpty {
		t.Fatalf("ended instance %+v", got)
	}

	t.Logf("view: %s is %s, %s, exit %d, stdout %s",
		got.Id, got.State, *got.Outcome, *got.ExitCode, got.Stdout)

	srv.readOutput(t, workload)

	read, err := srv.people.GetWorkloadWithResponse(t.Context(), workload.Id)
	if err != nil {
		panic(err)
	}

	if read.JSON200.FirstInstanceID != workload.FirstInstanceID {
		t.Errorf("workload %+v", read.JSON200)
	}
}

func (srv *server) readOutput(t *testing.T, workload *workloads.Workload) {
	t.Helper()

	output, err := srv.people.ReadWorkloadOutputWithResponse(t.Context(), workload.Id,
		workload.FirstInstanceID, workloads.ReadWorkloadOutputParamsStreamStdout,
		&workloads.ReadWorkloadOutputParams{Offset: "0", Size: "1024"})
	if err != nil {
		panic(err)
	}

	if string(output.Body) != "hello\n" {
		t.Fatalf("output %q", output.Body)
	}

	t.Logf("output: %q, to offset %s", output.Body,
		output.HTTPResponse.Header.Get("Afakt-Output-End"))

	_, err = srv.people.ReadWorkloadOutputWithResponse(t.Context(), workload.Id,
		workload.FirstInstanceID, workloads.ReadWorkloadOutputParamsStreamStdout,
		&workloads.ReadWorkloadOutputParams{Offset: "7", Size: "1"})
	if code(err) != "OutputOffsetPastEnd" {
		t.Errorf("read past the end: %v", err)
	}
}

// Liveness: a create wakes the open report of a worker with room, and a stop of
// a claimed instance reaches the worker.
func TestReportsWake(t *testing.T) {
	t.Parallel()

	srv := start(t)
	ctx, cancel := context.WithTimeout(t.Context(), answerNow)

	defer cancel()

	answers := make(chan *worker.ReportWorkerResponse, 1)

	go func() {
		answer, err := srv.report(ctx)
		if err != nil {
			t.Error(err)
		}

		answers <- answer
	}()

	srv.create(t)

	answer := <-answers
	if answer == nil || answer.JSON200 == nil || answer.JSON200.Reservations == nil {
		t.Fatalf("the open report got %+v", answer)
	}
}

func TestStops(t *testing.T) {
	t.Parallel()

	srv := start(t)
	workload, claim := srv.claimed(t)
	waiting := srv.create(t)

	srv.stopInstances(t, workload, waiting)

	if got := srv.viewInstance(t, waiting); got.Outcome == nil ||
		*got.Outcome != workloads.WorkloadInstanceOutcomeStopped {
		t.Errorf("a stopped instance without a claim: %+v", got)
	}

	answer, err := srv.report(t.Context(), worker.WorkerReportInstance{
		Id: workload.FirstInstanceID, Reservation: claim.Reservation,
		Phase: worker.WorkerReportInstancePhaseRunning, Progress: new(1),
		StartedAt: new("2026-12-30T12:00:00Z"),
	})
	if err != nil {
		panic(err)
	}

	stops := answer.JSON200.Stops
	if stops == nil || len(*stops) != 1 || (*stops)[0].Reason != "UserRequest" ||
		(*stops)[0].TerminationGrace != "3s" {
		t.Fatalf("stops %+v", stops)
	}

	if got := srv.viewInstance(t, workload); got.StartedAt == nil || got.StopReason == nil {
		t.Errorf("a claimed instance with a stop: %+v", got)
	}
}

func (srv *server) stopInstances(t *testing.T, stopped ...*workloads.Workload) {
	t.Helper()

	for _, one := range stopped {
		_, err := srv.people.StopWorkloadInstanceWithResponse(
			t.Context(),
			one.Id,
			one.FirstInstanceID,
			workloads.WorkloadStopRequest{TerminationGrace: new("3s")},
		)
		if err != nil {
			panic(err)
		}
	}
}

// A refused instance waits for another try, and shows the reason as the worker
// wrote it.
func TestRefusal(t *testing.T) {
	t.Parallel()

	srv := start(t)
	ctx := t.Context()
	workload := srv.create(t)

	answer, err := srv.report(ctx)
	if err != nil {
		panic(err)
	}

	reservation := (*answer.JSON200.Reservations)[0].Reservation

	_, err = srv.worker.RefuseInstanceWithResponse(
		ctx,
		workload.FirstInstanceID,
		worker.InstanceRefusal{
			Run: 1, Reservation: reservation, Reason: "ImageInAnotherCache",
			Message: new("elsewhere"),
		},
	)
	if err != nil {
		panic(err)
	}

	got := srv.viewInstance(t, workload)
	if got.State != workloads.WorkloadInstanceStateWaiting || got.Refusal == nil ||
		got.Refusal.Reason != "ImageInAnotherCache" || got.RetryAfter == nil || got.WorkerID != nil {
		t.Fatalf("refused start %+v", got)
	}
}

// Liveness: the module's end answers an open report.
func TestStopEndsReports(t *testing.T) {
	t.Parallel()

	srv := start(t)
	ctx, cancel := context.WithTimeout(t.Context(), answerNow)

	defer cancel()

	// The report has nothing to hear, so it's open when the module stops.
	go srv.stopAfter(ctx, time.Second)

	answer, err := srv.report(ctx)
	if err != nil {
		t.Fatal(err)

		return
	}

	if answer.JSON200.Reservations != nil {
		t.Fatalf("an empty server answered %+v", answer.JSON200)
	}
}

// A worker reads an answer without a control number and without lists as one to
// a replaced report. So only such a report gets it: a taken report with nothing
// to give gets the control number 0, and a report that repeats it is held.
func TestAnswerWithNothing(t *testing.T) {
	t.Parallel()

	srv := start(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*answerNow)

	defer cancel()

	first, err := srv.report(ctx)
	if err != nil {
		t.Fatal(err)

		return
	}

	nothing := first.JSON200
	if nothing.Control == nil || *nothing.Control != 0 ||
		nothing.Reservations != nil || nothing.Stops != nil {
		t.Fatalf("a taken report with nothing to give got %s", first.Body)
	}

	t.Logf("taken, nothing to give: %s", bytes.TrimSpace(first.Body))
	srv.heldUntilCreate(t, nothing.Control)

	srv.sequence = 0 // The next report is older than the saved one.

	replaced, err := srv.report(ctx)
	if err != nil {
		t.Fatal(err)

		return
	}

	t.Logf("replaced: %s", bytes.TrimSpace(replaced.Body))

	if body := strings.TrimSpace(string(replaced.Body)); body != "{}" {
		t.Errorf("a replaced report got %s", body)
	}
}

// heldUntilCreate reports with control, and sees that the report stays open
// until a create gives it a reservation.
func (srv *server) heldUntilCreate(t *testing.T, control *int) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), answerNow)
	defer cancel()

	srv.control = control
	answers := make(chan *worker.ReportWorkerResponse, 1)

	go func() {
		answer, err := srv.report(ctx)
		if err != nil {
			t.Error(err)
		}

		answers <- answer
	}()

	select {
	case answer := <-answers:
		t.Fatalf("a report with nothing new wasn't held: %+v", answer)
	case <-time.After(time.Second):
	}

	srv.create(t)

	answer := <-answers
	if answer == nil || answer.JSON200 == nil || answer.JSON200.Reservations == nil ||
		answer.JSON200.Control == nil || *answer.JSON200.Control <= *control {
		t.Fatalf("the held report got %+v", answer)
	}
}

// post sends a body as it is to the API socket.
func (srv *server) post(t *testing.T, path, body string) (common.Error, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, srv.raw.URL()+path, strings.NewReader(body),
	)
	if err != nil {
		panic(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := srv.raw.Do(request)
	if refused, ok := errors.AsType[*sdk.Error](err); ok {
		return refused.Problem, string(refused.Body)
	}

	if err != nil {
		panic(err)
	}

	defer func() { _ = response.Body.Close() }()

	raw, err := io.ReadAll(response.Body)
	if err != nil {
		panic(err)
	}

	var none common.Error

	return none, string(raw)
}

// Safety: a body that doesn't fit the closed schema records nothing, and no
// answer quotes it.
func TestCreateRefusals(t *testing.T) {
	t.Parallel()

	srv := start(t)

	const (
		head      = `{"type":"Job","resources":{"vcpus":1,"memory":"2GiB"},`
		container = `"containers":[{"name":"main","command":[],"image":"` + image + `"`
		reference = `{"name":"git","githubPersonalAccessToken":{"secretName":"private"}}`
	)

	for name, test := range map[string]struct{ body, code string }{
		"unknown field":        {head + container + `}],"private":1}`, invalidRequest},
		"unknown nested field": {head + container + `,"private":1}]}`, invalidRequest},
		"standard input":       {head + container + `,"stdin":"private"}]}`, invalidRequest},
		"retries":              {head + container + `}],"backoffLimit":2}`, invalidRequest},
		"a name twice":         {head + container + `}],"type":"Job"}`, invalidRequest},
		"another case":         {head + container + `}],"Credentials":[]}`, invalidRequest},
		"no resources":         {`{"type":"Job",` + container + `}]}`, invalidRequest},
		"not JSON":             {`private`, invalidRequest},
		"no digest": {
			head + `"containers":[{"name":"main","command":[],"image":"private"}]}`,
			"ImageDigestRequired",
		},
		"one credential name twice": {
			head + container + `}],"credentials":[` + reference + `,` + reference + `]}`,
			invalidRequest,
		},
	} {
		problem, answer := srv.post(t, "/api/v1/workloads", test.body)
		if problem.Code != test.code || strings.Contains(answer, "private") {
			t.Errorf("%s: %s", name, answer)
		}
	}

	// Nothing waits, so a worker with room gets nothing.
	ctx, cancel := context.WithTimeout(t.Context(), answerNow)
	defer cancel()

	go srv.stopAfter(ctx, time.Second)

	answer, err := srv.report(ctx)
	if err == nil && answer.JSON200.Reservations != nil {
		t.Errorf("a refused create left an instance: %+v", answer.JSON200.Reservations)
	}
}

// Safety: an invalid credential reference is refused before an instance can be reserved.
func TestCreateCredentialPlaceholderRefusals(t *testing.T) {
	t.Parallel()

	const (
		head = `{"type":"Job","resources":{"vcpus":1,"memory":"2GiB"},` +
			`"containers":[{"name":"main","command":[],"image":"` + image + `"}],"credentials":[`
		ref           = `{"name":"git","githubPersonalAccessToken":{"secretName":"private"}`
		ref2          = `{"name":"second","githubPersonalAccessToken":{"secretName":"private"}`
		placeholder   = `,"placeholder":{"envNames":["GH_TOKEN"]`
		good          = placeholder + `,"generate":true}}`
		generateField = "credentials[0].placeholder.generate"
		envField      = "credentials[0].placeholder.envNames[0]"
	)

	srv := start(t)

	for name, test := range map[string]struct{ credentials, field string }{
		"missing generate": {ref + placeholder + `}}`, generateField},
		"false generate":   {ref + placeholder + `,"generate":false}}`, generateField},
		"value": {
			ref + placeholder + `,"generate":true,"value":"private"}}`,
			"credentials[0].placeholder.value",
		},
		"required": {
			ref + placeholder + `,"generate":true,"required":false}}`,
			"credentials[0].placeholder.required",
		},
		"not an object":   {ref + `,"placeholder":5}`, "credentials[0].placeholder"},
		"duplicate entry": {ref + `},` + ref + `}`, "credentials[1].name"},
		"duplicate env":   {ref + good + "," + ref2 + good, "credentials[1].placeholder.envNames[0]"},
		"certificate env": {ref + `,"placeholder":{"envNames":["SSL_CERT_FILE"],"generate":true}}`, envField},
		"model env":       {ref + `,"placeholder":{"envNames":["CLAUDE_CODE_OAUTH_TOKEN"],"generate":true}}`, envField},
		"malformed name":  {ref + `,"placeholder":{"envNames":["A=B"],"generate":true}}`, envField},
		"too many names": {
			ref + `,"placeholder":{"envNames":["A","B","C","D","E"],"generate":true}}`,
			"credentials[0].placeholder.envNames",
		},
		"no provider": {ref + good, generateField},
	} {
		problem, answer := srv.post(t, "/api/v1/workloads", head+test.credentials+`]}`)
		if problem.Code != invalidRequest || problem.Errors == nil || len(*problem.Errors) != 1 ||
			(*problem.Errors)[0].Field != test.field || strings.Contains(answer, "private") {
			t.Errorf("%s: got %s, want InvalidRequest for %s", name, answer, test.field)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), answerNow)
	defer cancel()

	go srv.stopAfter(ctx, time.Second)

	answer, err := srv.report(ctx)
	if err == nil && answer.JSON200.Reservations != nil {
		t.Errorf("a refused placeholder left a reservation: %+v", answer.JSON200.Reservations)
	}
}

func (srv *server) stopAfter(ctx context.Context, delay time.Duration) {
	select {
	case <-time.After(delay):
		srv.stop()
	case <-ctx.Done():
	}
}
