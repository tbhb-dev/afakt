// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	workerhttp "go.tbhb.dev/afakt/internal/httpapi/worker"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	testWorkerID = "worker_01jzzzzzzzzzzzzzzzzzzzzzzz"
	testProfile  = "claude-code:primary"
)

type workerServer struct {
	reportArrived chan struct{}
	changeReady   chan struct{}
	firstChunk    chan struct{}
	sendRest      chan struct{}
	omitProfile   bool
	refuseClaim   bool
}

func (s *workerServer) answer(
	_ workerhttp.StrictHandlerFunc,
	_ string,
) workerhttp.StrictHandlerFunc {
	return func(
		ctx context.Context,
		_ http.ResponseWriter,
		_ *http.Request,
		request any,
	) (any, error) {
		switch req := request.(type) {
		case workerhttp.ReportWorkerRequestObject:
			return s.reportWorker(ctx, req)
		case workerhttp.GetInstancePreparationRequestObject:
			return s.getPreparation(req)
		case workerhttp.ClaimInstanceRequestObject:
			return s.claimInstance(req)
		case workerhttp.RefuseInstanceRequestObject:
			return s.refuseInstance(req)
		case workerhttp.AppendInstanceOutputRequestObject:
			return s.appendOutput(req)
		case workerhttp.ReportInstanceOutcomeRequestObject:
			return s.reportOutcome(req)
		case workerhttp.ConfirmInstanceEndRequestObject:
			return s.confirmEnd(req)
		default:
			return nil, errWrongRequest
		}
	}
}

func (s *workerServer) reportWorker(
	ctx context.Context,
	req workerhttp.ReportWorkerRequestObject,
) (any, error) {
	if req.Body == nil || req.Body.Id != testWorkerID || len(req.Body.Conditions) != 1 ||
		req.Body.Conditions[0].Status != worker.WorkerReportConditionStatusTrue {
		return nil, errWrongRequest
	}

	if s.reportArrived != nil {
		close(s.reportArrived)
	}

	if s.changeReady != nil {
		select {
		case <-s.changeReady:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	control := 5
	reservations := []worker.WorkerReservation{{Instance: instanceID, Reservation: 2}}
	stops := []worker.WorkerStop{{
		Instance:         instanceID,
		Reservation:      1,
		Reason:           "UserRequest",
		Signal:           worker.WorkerStopSignalINT,
		TerminationGrace: "10s",
		Unknown:          false,
	}}

	return workerhttp.ReportWorker200JSONResponse{
		Control:      &control,
		Removed:      nil,
		Reservations: &reservations,
		Stops:        &stops,
	}, nil
}

func (s *workerServer) getPreparation(
	req workerhttp.GetInstancePreparationRequestObject,
) (any, error) {
	if req.Id != instanceID || req.Params.Id != testWorkerID || req.Params.Run != 3 ||
		req.Params.Reservation != 2 {
		return nil, errWrongRequest
	}

	return workerhttp.GetInstancePreparation200JSONResponse{
		WorkloadID:  workloadID,
		Image:       "example.test/tools:1",
		ImageDigest: digest,
		Resources:   workloads.WorkloadResources{Vcpus: 2, Memory: "4GiB"},
		Disks: []worker.InstanceDisk{
			{Name: worker.InstanceDiskNameWorkspace, Size: "32GiB"},
			{Name: worker.InstanceDiskNameScratch, Size: "64GiB"},
		},
	}, nil
}

func (s *workerServer) claimInstance(req workerhttp.ClaimInstanceRequestObject) (any, error) {
	if req.Id != instanceID || req.Body == nil || req.Body.Id != testWorkerID ||
		req.Body.Run != 3 || req.Body.Reservation != 2 {
		return nil, errWrongRequest
	}

	if s.refuseClaim {
		var problem workerhttp.ClaimInstance409ApplicationProblemPlusJSONResponse

		problem.Code = "ClaimNotAccepted"
		problem.Status = http.StatusConflict
		problem.Detail = "reservation is no longer held"

		return problem, nil
	}

	var profile *string

	if !s.omitProfile {
		p := testProfile
		profile = &p
	}

	deadline := "2026-12-30T15:00:00Z"

	return workerhttp.ClaimInstance200JSONResponse{
		Ended: nil,
		Receipt: &worker.InstanceClaimReceipt{
			StdinContent: nil,

			Control:    6,
			Run:        3,
			ClaimedAt:  "2026-12-30T14:00:00Z",
			Deadline:   &deadline,
			ExpiresAt:  nil,
			Stopped:    false,
			Command:    workloads.WorkloadCommand{"make", "test"},
			LlmProfile: profile,
		},
	}, nil
}

func (s *workerServer) refuseInstance(req workerhttp.RefuseInstanceRequestObject) (any, error) {
	if req.Id != instanceID || req.Body == nil || req.Body.Id != testWorkerID ||
		req.Body.Reason != "DiskFull" {
		return nil, errWrongRequest
	}

	return workerhttp.RefuseInstance200JSONResponse{}, nil
}

func (s *workerServer) appendOutput(req workerhttp.AppendInstanceOutputRequestObject) (any, error) {
	if req.Id != instanceID || req.Params.Id != testWorkerID ||
		req.Params.Stream != worker.AppendInstanceOutputParamsStreamStdout ||
		req.Params.Digest != digest {
		return nil, errWrongRequest
	}

	var head [3]byte

	_, err := io.ReadFull(req.Body, head[:])
	if err != nil {
		return nil, fmt.Errorf("read first output bytes: %w", err)
	}

	if s.firstChunk != nil {
		close(s.firstChunk)
	}

	rest, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, fmt.Errorf("read remaining output bytes: %w", err)
	}

	next := req.Params.Offset + len(head) + len(rest)

	return workerhttp.AppendInstanceOutput200JSONResponse{
		NextOffset: next,
		Stop:       false,
	}, nil
}

func (s *workerServer) reportOutcome(
	req workerhttp.ReportInstanceOutcomeRequestObject,
) (any, error) {
	if req.Id != instanceID || req.Body == nil || req.Body.Id != testWorkerID ||
		req.Body.Result.ExitCode == nil || *req.Body.Result.ExitCode != 0 {
		return nil, errWrongRequest
	}

	return workerhttp.ReportInstanceOutcome200JSONResponse{}, nil
}

func (s *workerServer) confirmEnd(req workerhttp.ConfirmInstanceEndRequestObject) (any, error) {
	if req.Id != instanceID || req.Body == nil || req.Body.Id != testWorkerID ||
		!req.Body.CreationMarker {
		return nil, errWrongRequest
	}

	return workerhttp.ConfirmInstanceEnd200JSONResponse{}, nil
}

func workerClient(
	t *testing.T,
	handlers *workerServer,
	timeout time.Duration,
) *worker.ClientWithResponses {
	t.Helper()

	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	socket := filepath.Join(folder, "s")

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	handler := workerhttp.HandlerFromMux(
		workerhttp.NewStrictHandler(nil, []workerhttp.StrictMiddlewareFunc{handlers.answer}),
		http.NewServeMux(),
	)
	server := httptest.NewUnstartedServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handler.ServeHTTP(flushWriter{ResponseWriter: w}, r)
		}),
	)
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	client, err := worker.New(sdk.Config{
		Address:   "",
		Socket:    socket,
		CheckPeer: func(*net.UnixConn) error { return nil },
		Timeout:   timeout,
		MaxAnswer: 0,
	})
	if err != nil {
		panic(err)
	}

	return client
}

func sampleReport() worker.WorkerReport {
	phase := worker.WorkerReportInstancePhasePreparing

	return worker.WorkerReport{
		Id:       testWorkerID,
		Name:     "worker-one",
		Run:      3,
		Sequence: 1,
		Version:  "dev",
		Complete: nil,
		Control:  nil,
		Labels: worker.WorkerReportLabels{
			Os:           "linux",
			Architecture: "amd64",
			Hypervisor:   "cloud-hypervisor",
		},
		Capacity:         worker.WorkerResources{Cpus: 8, Memory: "16GiB", Workloads: 4},
		Allocatable:      worker.WorkerResources{Cpus: 6, Memory: "12GiB", Workloads: 3},
		WorkloadOverhead: worker.WorkerOverhead{Memory: "512MiB"},
		Conditions: []worker.WorkerReportCondition{{
			Type:   worker.WorkerReportConditionTypeReady,
			Status: worker.WorkerReportConditionStatusTrue,
			Reason: "",
		}},
		Instances: &[]worker.WorkerReportInstance{{
			Id:          instanceID,
			Reservation: 2,
			Phase:       phase,
			Progress:    nil,
			StartedAt:   nil,
		}},
	}
}

func newWorkerServer() *workerServer {
	return &workerServer{
		reportArrived: nil,
		changeReady:   nil,
		firstChunk:    nil,
		sendRest:      nil,
		omitProfile:   false,
		refuseClaim:   false,
	}
}

func TestWorkerHeldReport(t *testing.T) {
	t.Parallel()

	handlers := newWorkerServer()
	handlers.reportArrived = make(chan struct{})
	handlers.changeReady = make(chan struct{})
	// Short client default timeout proves the caller's context deadline keeps the report open.
	client := workerClient(t, handlers, 50*time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	answerCh := make(chan *worker.ReportWorkerResponse, 1)
	errCh := make(chan error, 1)

	go func() {
		resp, err := client.ReportWorkerWithResponse(ctx, sampleReport())

		answerCh <- resp

		errCh <- err
	}()

	select {
	case <-handlers.reportArrived:
	case <-ctx.Done():
		t.Fatal("report never reached server")
	}

	time.Sleep(100 * time.Millisecond)
	close(handlers.changeReady)

	assertHeldReportAnswer(t, <-answerCh, <-errCh)
}

func assertHeldReportAnswer(t *testing.T, resp *worker.ReportWorkerResponse, err error) {
	t.Helper()

	if err != nil || resp == nil || resp.JSON200 == nil {
		t.Fatalf("report failed: resp=%v err=%v", resp, err)

		return
	}

	answer := resp.JSON200
	if answer.Control == nil || *answer.Control != 5 ||
		answer.Reservations == nil || len(*answer.Reservations) != 1 ||
		answer.Stops == nil || len(*answer.Stops) != 1 {
		t.Errorf("unexpected report answer: %+v", answer)
	}
}

func TestWorkerOperations(t *testing.T) {
	t.Parallel()

	handlers := newWorkerServer()
	client := workerClient(t, handlers, 5*time.Second)

	checkWorkerPreparation(t, client)
	checkWorkerClaims(t, client, handlers)
	checkWorkerLifecycle(t, client, handlers)
}

func checkWorkerPreparation(t *testing.T, client *worker.ClientWithResponses) {
	t.Helper()

	ctx := t.Context()
	prep, err := client.GetInstancePreparationWithResponse(
		ctx,
		instanceID,
		&worker.GetInstancePreparationParams{Id: testWorkerID, Run: 3, Reservation: 2},
	)

	if err != nil || prep == nil || prep.JSON200 == nil || prep.JSON200.WorkloadID != workloadID ||
		prep.JSON200.Resources.Vcpus != 2 || len(prep.JSON200.Disks) != 2 ||
		prep.JSON200.Disks[0].Name != worker.InstanceDiskNameWorkspace {
		t.Fatalf("preparation: resp=%v err=%v", prep, err)
	}
}

func checkWorkerClaims(
	t *testing.T,
	client *worker.ClientWithResponses,
	handlers *workerServer,
) {
	t.Helper()

	ctx := t.Context()
	req := worker.InstanceClaimRequest{Id: testWorkerID, Run: 3, Reservation: 2}

	checkClaimWithProfile(t, client, req)

	handlers.omitProfile = true
	withoutProfile, err := client.ClaimInstanceWithResponse(ctx, instanceID, req)

	if err != nil || withoutProfile == nil || withoutProfile.JSON200 == nil ||
		withoutProfile.JSON200.Receipt == nil || withoutProfile.JSON200.Receipt.LlmProfile != nil {
		t.Fatalf("claim without profile: resp=%v err=%v", withoutProfile, err)
	}

	handlers.refuseClaim = true
	_, err = client.ClaimInstanceWithResponse(ctx, instanceID, req)

	refused, ok := errors.AsType[*sdk.Error](err)
	if !ok || refused.Status != http.StatusConflict || refused.Problem.Code != "ClaimNotAccepted" {
		t.Errorf("expected ClaimNotAccepted refusal, got %v", err)
	}
}

func checkClaimWithProfile(
	t *testing.T,
	client *worker.ClientWithResponses,
	req worker.InstanceClaimRequest,
) {
	t.Helper()

	claimed, err := client.ClaimInstanceWithResponse(t.Context(), instanceID, req)
	if err != nil || claimed == nil || claimed.JSON200 == nil || claimed.JSON200.Receipt == nil ||
		!slices.Equal(claimed.JSON200.Receipt.Command, []string{"make", "test"}) ||
		claimed.JSON200.Receipt.LlmProfile == nil ||
		*claimed.JSON200.Receipt.LlmProfile != testProfile {
		t.Fatalf("claim with profile: resp=%v err=%v", claimed, err)
	}
}

func checkWorkerLifecycle(
	t *testing.T,
	client *worker.ClientWithResponses,
	handlers *workerServer,
) {
	t.Helper()

	ctx := t.Context()
	handlers.refuseClaim = false

	refusalResp, err := client.RefuseInstanceWithResponse(ctx, instanceID, worker.InstanceRefusal{
		Id:          testWorkerID,
		Run:         3,
		Reservation: 2,
		Reason:      "DiskFull",
		Message:     nil,
	})
	if err != nil || refusalResp == nil || refusalResp.JSON200 == nil {
		t.Fatalf("refuse instance: resp=%v err=%v", refusalResp, err)
	}

	exitCode := 0
	result := worker.InstanceResult{
		ExitCode:   &exitCode,
		Reason:     nil,
		StartedAt:  nil,
		FinishedAt: nil,
		Stdout:     worker.InstanceStreamResult{Size: 6, Missing: false},
		Stderr:     worker.InstanceStreamResult{Size: 0, Missing: false},
	}

	outcomeResp, err := client.ReportInstanceOutcomeWithResponse(
		ctx,
		instanceID,
		worker.InstanceOutcomeReport{
			Id:          testWorkerID,
			Run:         3,
			Reservation: 2,
			Result:      result,
		},
	)
	if err != nil || outcomeResp == nil || outcomeResp.JSON200 == nil {
		t.Fatalf("report outcome: resp=%v err=%v", outcomeResp, err)
	}

	endResp, err := client.ConfirmInstanceEndWithResponse(ctx, instanceID, worker.InstanceEndReport{
		Id:             testWorkerID,
		Run:            3,
		Reservation:    2,
		Result:         result,
		CreationMarker: true,
	})
	if err != nil || endResp == nil || endResp.JSON200 == nil {
		t.Fatalf("confirm end: resp=%v err=%v", endResp, err)
	}
}

func TestWorkerOutputStream(t *testing.T) {
	t.Parallel()

	handlers := newWorkerServer()
	handlers.firstChunk = make(chan struct{})
	handlers.sendRest = make(chan struct{})
	client := workerClient(t, handlers, 5*time.Second)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }()

	go func() {
		defer func() { _ = writer.Close() }()

		_, err := io.WriteString(writer, "abc")
		if err != nil {
			return
		}

		select {
		case <-handlers.firstChunk:
			_, _ = io.WriteString(writer, "def")
		case <-ctx.Done():
		}
	}()

	first, err := client.AppendInstanceOutputWithBodyWithResponse(
		ctx,
		instanceID,
		&worker.AppendInstanceOutputParams{
			Id:          testWorkerID,
			Run:         3,
			Reservation: 2,
			Stream:      worker.AppendInstanceOutputParamsStreamStdout,
			Offset:      0,
			Digest:      digest,
		},
		octets,
		reader,
	)
	if err != nil || first == nil || first.JSON200 == nil || first.JSON200.NextOffset != 6 ||
		first.JSON200.Stop {
		t.Fatalf("first output part: resp=%v err=%v", first, err)
	}
}
