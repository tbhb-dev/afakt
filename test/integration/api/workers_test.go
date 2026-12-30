// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The generated server of a group and its generated client, together.
package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
type fake struct {
	server.StrictServerInterface // Nil, because answer replaces each of its methods.

	got []string
}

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

// answer takes the place of the methods, after the generated server has decoded the request into its object.
func (f *fake) answer(server.StrictHandlerFunc, string) server.StrictHandlerFunc {
	return func(_ context.Context, _ http.ResponseWriter, _ *http.Request, request any) (any, error) {
		switch request := request.(type) {
		case server.ListWorkersRequestObject:
			f.got = append(f.got, "list")

			return server.ListWorkers200JSONResponse{Workers: []workers.Worker{studio(false)}}, nil
		case server.GetWorkerRequestObject:
			return f.get(request.Ref), nil
		case server.UpdateWorkerRequestObject:
			return f.update(request), nil
		case server.RemoveWorkerRequestObject:
			return f.remove(request), nil
		case server.CordonWorkerRequestObject:
			f.got = append(f.got, "cordon", request.Ref, request.Params.IfMatch)

			return server.CordonWorker200JSONResponse{
				Body: studio(true), Headers: server.CordonWorker200ResponseHeaders{ETag: tag},
			}, nil
		case server.UncordonWorkerRequestObject:
			f.got = append(f.got, "uncordon", request.Ref, request.Params.IfMatch)

			return server.UncordonWorker200JSONResponse{
				Body: studio(false), Headers: server.UncordonWorker200ResponseHeaders{ETag: tag},
			}, nil
		default:
			return nil, fmt.Errorf("%w: %T", errors.ErrUnsupported, request)
		}
	}
}

func (f *fake) get(ref string) any {
	f.got = append(f.got, "get", ref)

	if ref != name {
		var missing server.GetWorkerdefaultApplicationProblemPlusJSONResponse

		missing.StatusCode, missing.Body.Code, missing.Body.Detail = http.StatusNotFound, "WorkerNotFound",
			"no such worker"

		return missing
	}

	return server.GetWorker200JSONResponse{
		Body:    studio(false),
		Headers: server.GetWorker200ResponseHeaders{ETag: tag},
	}
}

func (f *fake) update(request server.UpdateWorkerRequestObject) any {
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
	}
}

func (f *fake) remove(request server.RemoveWorkerRequestObject) any {
	force := request.Params.Force != nil && *request.Params.Force
	f.got = append(f.got, "remove", request.Ref, request.Params.IfMatch, strconv.FormatBool(force))

	if !force {
		var refused server.RemoveWorker409ApplicationProblemPlusJSONResponse

		refused.Code, refused.Status, refused.Workloads = "WorkerHasWorkloads", http.StatusConflict, held()

		return refused
	}

	return server.RemoveWorker200JSONResponse{Id: workerID, Name: name, Workloads: held()}
}

// shortFolder is for a socket, whose path has a limit that the one of t.TempDir passes under Bazel.
func shortFolder() (string, error) { return os.MkdirTemp("/tmp", "api") }

// serve answers on a Unix socket with the generated server, and returns a client of it.
func serve(t *testing.T, handlers *fake) *workers.ClientWithResponses {
	t.Helper()

	// A socket's path has a short limit, which a test's own folder can pass.
	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(folder, "s")

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	answering := httptest.NewUnstartedServer(
		server.HandlerFromMux(
			server.NewStrictHandler(
				handlers,
				[]server.StrictMiddlewareFunc{handlers.answer},
			),
			http.NewServeMux(),
		),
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

	handlers := &fake{StrictServerInterface: nil, got: nil}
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

	client, ctx := serve(t, &fake{StrictServerInterface: nil, got: nil}), t.Context()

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
