// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	workloadhttp "go.tbhb.dev/afakt/internal/httpapi/workload"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

// recordWorkspace answers a supervisor's record of a workspace, as long as it has
// what the test sent.
func recordWorkspace(
	_ workloadhttp.StrictHandlerFunc, _ string,
) workloadhttp.StrictHandlerFunc {
	return func(
		_ context.Context, _ http.ResponseWriter, _ *http.Request, request any,
	) (any, error) {
		req, ok := request.(workloadhttp.RecordInstanceWorkspaceRequestObject)
		if !ok || req.Id != instanceID || req.Body == nil || req.Body.Id == nil ||
			*req.Body.Id != testWorkerID ||
			req.Body.Branch == nil || *req.Body.Branch != "trunk" {
			return nil, errWrongRequest
		}

		return workloadhttp.RecordInstanceWorkspace204Response{}, nil
	}
}

func TestWorkloadWorkspaceOperation(t *testing.T) {
	t.Parallel()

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

	server := httptest.NewUnstartedServer(workloadhttp.HandlerFromMux(
		workloadhttp.NewStrictHandler(nil, []workloadhttp.StrictMiddlewareFunc{recordWorkspace}),
		http.NewServeMux(),
	))
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	client, err := workload.NewFromConfig(sdk.Config{
		Address:   "",
		Socket:    socket,
		CheckPeer: func(*net.UnixConn) error { return nil },
		Timeout:   0,
		MaxAnswer: 0,
	})
	if err != nil || client == nil {
		t.Fatal(err)

		return
	}

	branch := "trunk"

	answer, err := client.RecordInstanceWorkspaceWithResponse(t.Context(), instanceID,
		workload.InstanceWorkspace{
			Id: new(testWorkerID), Run: new(3), Reservation: new(2),
			Commit: strings.Repeat("a", 40),
			Branch: &branch,
		})
	if err != nil || answer == nil || answer.StatusCode() != http.StatusNoContent {
		t.Fatalf("record the workspace: %v, %v", answer, err)
	}
}
