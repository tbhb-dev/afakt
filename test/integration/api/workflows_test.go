// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	server "go.tbhb.dev/afakt/internal/httpapi/workflows"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workflows"
)

func TestListWorkflows(t *testing.T) {
	t.Parallel()

	client := serveWorkflows(t)

	list, err := client.ListWorkflowsWithResponse(
		t.Context(),
		func(_ context.Context, req *http.Request) error {
			req.Header.Set("Authorization", "Test known")

			return nil
		},
	)
	if err != nil || list == nil {
		t.Fatalf("list workflows: %v", err)

		return
	}

	if list.StatusCode() != http.StatusOK || list.JSON200 == nil ||
		strings.TrimSpace(string(list.Body)) != `{"workflows":[]}` {
		t.Fatalf("list workflows returned %d %s", list.StatusCode(), list.Body)
	}

	_, err = client.ListWorkflowsWithResponse(t.Context())

	problem, ok := errors.AsType[*sdk.Error](err)
	if !ok || problem.Status != http.StatusForbidden || problem.Problem.Code != "NotAllowed" ||
		problem.Header.Get("Content-Type") != problemdetails.ContentType {
		t.Fatalf("unknown caller got %v", err)
	}
}

func serveWorkflows(t *testing.T) *workflows.ClientWithResponses {
	t.Helper()

	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	socket := filepath.Join(folder, "s")
	mux := http.NewServeMux()
	log := slog.New(slog.DiscardHandler)
	server.RegisterHTTP(mux, log)

	httpd := httpserver.New(log, mux, httpserver.Options{
		Socket: socket,
		Caller: func(req *http.Request) (httpserver.Caller, error) {
			if req.Header.Get("Authorization") == "Test known" {
				return httpserver.Caller{Actor: "workflow-reader"}, nil
			}

			return httpserver.Caller{}, problemdetails.New(
				http.StatusForbidden,
				"NotAllowed",
				"caller is unknown",
			)
		},
	})

	err = httpd.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- httpd.Run(t.Context()) }()

	t.Cleanup(func() {
		err := <-done
		if err != nil {
			t.Error(err)
		}
	})

	transport, err := sdk.New(sdk.Config{
		Address: "", Socket: socket,
		CheckPeer: func(*net.UnixConn) error { return nil }, Timeout: 0, MaxAnswer: 0,
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	client, err := workflows.NewClientWithResponses(
		transport.URL(),
		workflows.WithHTTPClient(transport),
	)
	if err != nil {
		panic(err)
	}

	return client
}
