// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The generated server of a group and its generated client, together.
package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	server "go.tbhb.dev/afakt/internal/httpapi/workers"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

const (
	tag      = `"worker_a:2"`
	name     = "studio"
	workerID = "worker_a"
)

// fake is a server with one worker, which has one workload. It notes what each operation got.
type fake struct{ got []string }

func studio(unschedulable bool) workers.Worker {
	var one workers.Worker

	one.Id, one.Name, one.Spec.Unschedulable = workerID, name, unschedulable

	return one
}

func held() workers.WorkerWorkloads {
	return workers.WorkerWorkloads{Total: 1, Items: []workers.WorkerWorkload{
		{Id: "workload_b", Name: nil, State: workers.WorkerWorkloadStateRunning},
	}}
}

//nolint:ireturn // The generated StrictServerInterface sets each result's type.
func (f *fake) ListWorkers(
	context.Context, server.ListWorkersRequestObject,
) (server.ListWorkersResponseObject, error) {
	f.got = append(f.got, "list")

	return server.ListWorkers200JSONResponse{Workers: []workers.Worker{studio(false)}}, nil
}

//nolint:ireturn // The generated StrictServerInterface sets each result's type.
func (f *fake) GetWorker(
	_ context.Context, request server.GetWorkerRequestObject,
) (server.GetWorkerResponseObject, error) {
	f.got = append(f.got, "get", request.Ref)

	if request.Ref != name {
		var missing server.GetWorkerdefaultApplicationProblemPlusJSONResponse

		missing.StatusCode, missing.Body.Code, missing.Body.Detail = http.StatusNotFound, "WorkerNotFound",
			"no such worker"

		return missing, nil
	}

	return server.GetWorker200JSONResponse{
		Body: studio(false), Headers: server.GetWorker200ResponseHeaders{ETag: tag},
	}, nil
}

//nolint:ireturn // The generated StrictServerInterface sets each result's type.
func (f *fake) UpdateWorker(
	_ context.Context, request server.UpdateWorkerRequestObject,
) (server.UpdateWorkerResponseObject, error) {
	change := (*request.Body)[0]
	f.got = append(
		f.got,
		"update",
		request.Ref,
		request.Params.IfMatch,
		string(change.Op),
		change.Path,
		*change.Value,
	)

	return server.UpdateWorker200JSONResponse{
		Body: studio(false), Headers: server.UpdateWorker200ResponseHeaders{ETag: tag},
	}, nil
}

//nolint:ireturn // The generated StrictServerInterface sets each result's type.
func (f *fake) RemoveWorker(
	_ context.Context, request server.RemoveWorkerRequestObject,
) (server.RemoveWorkerResponseObject, error) {
	force := request.Params.Force != nil && *request.Params.Force
	f.got = append(f.got, "remove", request.Ref, request.Params.IfMatch, strconv.FormatBool(force))

	if !force {
		var refused server.RemoveWorker409ApplicationProblemPlusJSONResponse

		refused.Code, refused.Status, refused.Workloads = "WorkerHasWorkloads", http.StatusConflict, held()

		return refused, nil
	}

	return server.RemoveWorker200JSONResponse{Id: workerID, Name: name, Workloads: held()}, nil
}

//nolint:ireturn // The generated StrictServerInterface sets each result's type.
func (f *fake) CordonWorker(
	_ context.Context, request server.CordonWorkerRequestObject,
) (server.CordonWorkerResponseObject, error) {
	f.got = append(f.got, "cordon", request.Ref, request.Params.IfMatch)

	return server.CordonWorker200JSONResponse{
		Body: studio(true), Headers: server.CordonWorker200ResponseHeaders{ETag: tag},
	}, nil
}

//nolint:ireturn // The generated StrictServerInterface sets each result's type.
func (f *fake) UncordonWorker(
	_ context.Context, request server.UncordonWorkerRequestObject,
) (server.UncordonWorkerResponseObject, error) {
	f.got = append(f.got, "uncordon", request.Ref, request.Params.IfMatch)

	return server.UncordonWorker200JSONResponse{
		Body: studio(false), Headers: server.UncordonWorker200ResponseHeaders{ETag: tag},
	}, nil
}

// serve answers on a Unix socket with the generated server, and returns a client of it.
func serve(t *testing.T, handlers server.StrictServerInterface) *workers.ClientWithResponses {
	t.Helper()

	// A socket's path has a short limit, which a test's own folder can pass.
	//nolint:usetesting // A socket path in t.TempDir is too long.
	folder, err := os.MkdirTemp("/tmp", "sdk")
	if err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(folder, "s")

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	answering := httptest.NewUnstartedServer(
		server.HandlerFromMux(server.NewStrictHandler(handlers, nil), http.NewServeMux()),
	)
	answering.Listener = listener
	answering.Start()
	t.Cleanup(func() {
		answering.Close()

		_ = os.RemoveAll(folder)
	})

	transport, err := sdk.New(sdk.Config{
		Address:   "",
		Socket:    socket,
		CheckPeer: func(*net.UnixConn) error { return nil },
		Timeout:   0,
		MaxAnswer: 0,
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	client, err := workers.NewClientWithResponses(
		transport.URL(),
		workers.WithHTTPClient(transport),
	)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return client
}

// reads calls the operations that change nothing.
func reads(ctx context.Context, t *testing.T, client *workers.ClientWithResponses) {
	t.Helper()

	list, err := client.ListWorkersWithResponse(ctx)
	if err != nil || len(list.JSON200.Workers) != 1 || list.JSON200.Workers[0].Name != name {
		t.Fatalf("list: %v", err)
	}

	got, err := client.GetWorkerWithResponse(ctx, name)
	if err != nil || got.JSON200.Id != workerID || got.Headers200.ETag != tag {
		t.Fatalf("get: %v", err)
	}
}

// changes calls the operations that change a worker.
func changes(ctx context.Context, t *testing.T, client *workers.ClientWithResponses) {
	t.Helper()

	value := "attic"

	changed, err := client.UpdateWorkerWithApplicationJSONPatchPlusJSONBodyWithResponse(ctx, name,
		&workers.UpdateWorkerParams{IfMatch: tag}, workers.UpdateWorkerRequest{
			{Op: workers.WorkerPatchOpAdd, Path: "/labels/room", Value: &value},
		})
	if err != nil || changed.JSON200.Name != name || changed.Headers200.ETag != tag {
		t.Fatalf("update: %v", err)
	}

	closed, err := client.CordonWorkerWithResponse(
		ctx,
		name,
		&workers.CordonWorkerParams{IfMatch: tag},
	)
	if err != nil || !closed.JSON200.Spec.Unschedulable {
		t.Fatalf("cordon: %v", err)
	}

	open, err := client.UncordonWorkerWithResponse(
		ctx,
		name,
		&workers.UncordonWorkerParams{IfMatch: tag},
	)
	if err != nil || open.JSON200.Spec.Unschedulable {
		t.Fatalf("uncordon: %v", err)
	}
}

func TestEachOperation(t *testing.T) {
	t.Parallel()

	handlers := &fake{got: nil}
	client, ctx := serve(t, handlers), t.Context()

	reads(ctx, t, client)
	changes(ctx, t, client)

	force := true

	removed, err := client.RemoveWorkerWithResponse(ctx, name,
		&workers.RemoveWorkerParams{Force: &force, IfMatch: tag})
	if err != nil || removed.JSON200.Workloads.Total != 1 {
		t.Fatalf("remove: %v", err)
	}

	want := []string{
		"list", "get", name, "update", name, tag, "add", "/labels/room", "attic",
		"cordon", name, tag, "uncordon", name, tag, "remove", name, tag, "true",
	}
	if !slices.Equal(handlers.got, want) {
		t.Errorf("the server got %q", handlers.got)
	}
}

// A problem comes back as an error that holds it, also with what one operation adds.
func TestProblems(t *testing.T) {
	t.Parallel()

	client, ctx := serve(t, &fake{got: nil}), t.Context()

	_, err := client.GetWorkerWithResponse(ctx, "attic")

	problem, isProblem := errors.AsType[*sdk.Error](err)
	if !isProblem || problem.Status != http.StatusNotFound ||
		problem.Error() != "WorkerNotFound: no such worker" {
		t.Fatalf("got %v", err)
	}

	_, err = client.RemoveWorkerWithResponse(
		ctx,
		name,
		&workers.RemoveWorkerParams{Force: nil, IfMatch: tag},
	)

	problem, isProblem = errors.AsType[*sdk.Error](err)
	if !isProblem {
		t.Fatalf("got %v", err)
	}

	var refused workers.WorkerHasWorkloads

	err = json.Unmarshal(problem.Body, &refused)
	if err != nil || problem.Status != http.StatusConflict ||
		refused.Workloads.Items[0].Id != "workload_b" {
		t.Errorf("got %q, %v", problem.Body, err)
	}
}
