// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	server "go.tbhb.dev/afakt/internal/httpapi/workloads"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	workloadID = "workload_01jzzzzzzzzzzzzzzzzzzzzzzz"
	instanceID = "workload_instance_01jzzzzzzzzzzzzzzzzzzzzzzz"
	digest     = "sha256:bef57ec7f53a6d40beb640a780a639c83bc29ac8a9816f1fc6c5c6dcd93c4721"
	contentID  = "workload_content_01jzzzzzzzzzzzzzzzzzzzzzzz"
	octets     = "application/octet-stream"
)

var errWrongRequest = errors.New("unexpected request")

type workloadServer struct {
	inputStarted   chan struct{}
	finishOutput   chan struct{}
	outputCanceled chan struct{}
	cutOutput      bool
}

// answer uses the generated strict decoder and visitors with in-memory responses.
func (s workloadServer) answer(_ server.StrictHandlerFunc, _ string) server.StrictHandlerFunc {
	return func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, request any) (any, error) {
		switch request := request.(type) {
		case server.GetWorkloadRequestObject:
			return s.getWorkload(request)
		case server.GetWorkloadInstanceRequestObject:
			return s.getWorkloadInstance(request)
		case server.StopWorkloadInstanceRequestObject:
			return s.stopWorkloadInstance(request)
		case server.CreateWorkloadInputRequestObject:
			return s.createWorkloadInput(request)
		case server.ReadWorkloadOutputRequestObject:
			return s.readWorkloadOutput(ctx, request)
		default:
			return nil, errWrongRequest
		}
	}
}

func (workloadServer) getWorkload(request server.GetWorkloadRequestObject) (any, error) {
	if request.Id != workloadID {
		var answer server.GetWorkload404ApplicationProblemPlusJSONResponse

		answer.Code, answer.Status = "NotFound", http.StatusNotFound

		return answer, nil
	}

	var answer server.GetWorkload200JSONResponse

	answer.Id, answer.Status.Phase = workloadID, workloads.WorkloadStatusPhaseActive
	answer.FirstInstanceID = instanceID

	return answer, nil
}

func (workloadServer) getWorkloadInstance(
	request server.GetWorkloadInstanceRequestObject,
) (any, error) {
	if request.Id != workloadID || request.Instance != instanceID {
		return nil, errWrongRequest
	}

	var answer server.GetWorkloadInstance200JSONResponse

	answer.Id, answer.WorkloadID = instanceID, workloadID
	answer.Status.Phase = workloads.WorkloadInstanceStatusPhaseRunning

	return answer, nil
}

func (workloadServer) stopWorkloadInstance(
	request server.StopWorkloadInstanceRequestObject,
) (any, error) {
	if request.Id != workloadID || request.Instance != instanceID ||
		request.Body == nil || request.Body.TerminationGrace == nil || *request.Body.TerminationGrace != "2s" {
		return nil, errWrongRequest
	}

	var answer server.StopWorkloadInstance200JSONResponse

	answer.Id, answer.WorkloadID = instanceID, workloadID
	answer.Status.Phase = workloads.WorkloadInstanceStatusPhaseStopping

	return answer, nil
}

func (s workloadServer) createWorkloadInput(
	request server.CreateWorkloadInputRequestObject,
) (any, error) {
	var first [3]byte

	_, err := io.ReadFull(request.Body, first[:])
	if err != nil {
		return nil, fmt.Errorf("read the instance of the upload: %w", err)
	}

	close(s.inputStarted)

	rest, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, fmt.Errorf("read the rest of the upload: %w", err)
	}

	if string(first[:]) != "abc" || string(rest) != "def" || request.Params.Size != "6" ||
		request.Params.Digest != digest {
		return nil, errWrongRequest
	}

	return server.CreateWorkloadInput201JSONResponse{Id: contentID, Digest: digest, Size: 6}, nil
}

func (s workloadServer) readWorkloadOutput(ctx context.Context,
	request server.ReadWorkloadOutputRequestObject,
) (any, error) {
	wantRange := workloads.ReadWorkloadOutputParams{Offset: "0", Size: "11"}
	if request.Id != workloadID || request.Instance != instanceID ||
		request.Stream != workloads.ReadWorkloadOutputParamsStreamStdout ||
		request.Params != wantRange {
		return nil, errWrongRequest
	}

	reader, writer := io.Pipe()

	go func() {
		defer close(s.outputCanceled)
		defer func() { _ = writer.Close() }()

		_, err := io.WriteString(writer, "hello ")
		if err != nil || s.cutOutput {
			return
		}

		select {
		case <-s.finishOutput:
		case <-ctx.Done():
			return
		}

		_, err = io.WriteString(writer, "world")
		if err != nil {
			return
		}

		<-ctx.Done()
	}()

	return server.ReadWorkloadOutput200ApplicationoctetStreamResponse{
		Body:          reader,
		ContentLength: 0,
		Headers: server.ReadWorkloadOutput200ResponseHeaders{
			AfaktOutputEnd:   11,
			AfaktOutputState: workloads.WorkloadOutputStateOpen,
			ContentLength:    11,
		},
	}, nil
}

// flushWriter sends each test chunk as soon as the generated visitor copies it.
type flushWriter struct{ http.ResponseWriter }

func (w flushWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if err != nil {
		return n, err
	}

	return n, http.NewResponseController(w.ResponseWriter).Flush()
}

func workloadClient(t *testing.T, handlers workloadServer) *workloads.ClientWithResponses {
	t.Helper()

	handler := server.HandlerFromMux(
		server.NewStrictHandler(nil, []server.StrictMiddlewareFunc{handlers.answer}),
		http.NewServeMux(),
	)

	return newWorkloadsClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(flushWriter{ResponseWriter: w}, r)
	}))
}

func newWorkloadsClient(t *testing.T, handler http.Handler) *workloads.ClientWithResponses {
	t.Helper()

	transport := serveUnix(t, handler)

	client, err := workloads.NewClientWithResponses(
		transport.URL(),
		workloads.WithHTTPClient(transport),
	)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return client
}

func TestWorkloadOperations(t *testing.T) {
	t.Parallel()

	handlers := workloadServer{
		inputStarted:   make(chan struct{}),
		finishOutput:   nil,
		outputCanceled: nil,
		cutOutput:      false,
	}
	client := workloadClient(t, handlers)
	ctx := t.Context()

	checkWorkloadReads(t, client)

	stopped, err := client.StopWorkloadInstanceWithResponse(ctx, workloadID, instanceID,
		workloads.WorkloadStopRequest{TerminationGrace: new("2s")})
	if err != nil || stopped.JSON200 == nil ||
		stopped.JSON200.Status.Phase != workloads.WorkloadInstanceStatusPhaseStopping {
		t.Fatalf("stop instance: %v", err)
	}

	testUpload(t, client, handlers.inputStarted)

	_, err = client.GetWorkloadWithResponse(ctx, "absent")
	refused, ok := errors.AsType[*sdk.Error](err)

	if !ok || refused.Status != http.StatusNotFound || refused.Problem.Code != "NotFound" {
		t.Errorf("get missing workload: %v", err)
	}
}

func checkWorkloadReads(t *testing.T, client *workloads.ClientWithResponses) {
	t.Helper()

	ctx := t.Context()

	got, err := client.GetWorkloadWithResponse(ctx, workloadID)
	if err != nil || got.JSON200 == nil ||
		got.JSON200.Status.Phase != workloads.WorkloadStatusPhaseActive {
		t.Fatalf("get workload: %v", err)
	}

	instance, err := client.GetWorkloadInstanceWithResponse(ctx, workloadID, instanceID)
	if err != nil || instance.JSON200 == nil ||
		instance.JSON200.Status.Phase != workloads.WorkloadInstanceStatusPhaseRunning {
		t.Fatalf("get instance: %v", err)
	}
}

func testUpload(t *testing.T, client *workloads.ClientWithResponses, inputStarted <-chan struct{}) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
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
		case <-inputStarted:
			_, _ = io.WriteString(writer, "def")
		case <-ctx.Done():
		}
	}()

	stored, err := client.CreateWorkloadInputWithBodyWithResponse(ctx,
		&workloads.CreateWorkloadInputParams{Size: "6", Digest: digest}, octets, reader)
	if err != nil || stored.JSON201 == nil || stored.JSON201.Id != contentID {
		t.Fatalf("upload input: %v", err)
	}
}

func TestWorkloadOutputStream(t *testing.T) {
	t.Parallel()

	handlers := workloadServer{
		inputStarted:   nil,
		finishOutput:   make(chan struct{}),
		outputCanceled: make(chan struct{}),
		cutOutput:      false,
	}
	client := workloadClient(t, handlers)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	response, err := client.ReadWorkloadOutput(
		ctx,
		workloadID,
		instanceID,
		workloads.ReadWorkloadOutputParamsStreamStdout,
		&workloads.ReadWorkloadOutputParams{Offset: "0", Size: "11"},
	)
	if err != nil {
		t.Fatal(err)

		return
	}
	defer func() { _ = response.Body.Close() }()

	if response.Header.Get("Afakt-Output-State") != "Open" ||
		response.Header.Get("Afakt-Output-End") != "11" || response.ContentLength != 11 {
		t.Errorf("output headers: %v", response.Header)
	}

	err = readChunk(response.Body, "hello ")
	if err != nil {
		t.Fatal(err)
	}

	close(handlers.finishOutput)

	err = readChunk(response.Body, "world")
	if err != nil {
		t.Fatal(err)
	}

	err = response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-handlers.outputCanceled:
	case <-ctx.Done():
		t.Fatal("the output source stayed open after the caller closed the body")
	}
}

func TestWorkloadOutputTruncated(t *testing.T) {
	t.Parallel()

	client := workloadClient(t, workloadServer{
		inputStarted:   nil,
		finishOutput:   nil,
		outputCanceled: make(chan struct{}),
		cutOutput:      true,
	})

	response, err := client.ReadWorkloadOutput(
		t.Context(), workloadID, instanceID, workloads.ReadWorkloadOutputParamsStreamStdout,
		&workloads.ReadWorkloadOutputParams{Offset: "0", Size: "11"},
	)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	data, err := io.ReadAll(response.Body)
	if string(data) != "hello " || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("truncated output: read %q with error %v", data, err)
	}
}

func readChunk(reader io.Reader, want string) error {
	data := make([]byte, len(want))

	_, err := io.ReadFull(reader, data)
	if err != nil {
		return fmt.Errorf("read output chunk: %w", err)
	}

	if string(data) != want {
		return fmt.Errorf("%w: output was %q, want %q", errWrongRequest, data, want)
	}

	return nil
}
