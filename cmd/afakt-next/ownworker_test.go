// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
)

// ownFolder makes the folder of a worker, as a worker makes it.
func ownFolder(t *testing.T) string {
	t.Helper()

	parent, err := folderstest.Absolute()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(parent) })

	folder := filepath.Join(parent, "w")

	err = folders.PrepareDirectory(folder)
	if err != nil {
		t.Fatal(err)
	}

	return folder
}

// listens serves the worker's socket in folder, and counts what arrives there.
func listens(t *testing.T, folder string) *atomic.Int32 {
	t.Helper()

	requests := new(atomic.Int32)

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix",
		filepath.Join(folder, workloads.WorkerSocket))
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) { requests.Add(1) },
	))
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	return requests
}

// ask sends one request to the worker of folder, as the commands do.
func ask(ctx context.Context, folder string) error {
	client, err := worker(folder)
	if err != nil {
		return err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, client.URL(), http.NoBody)
	if err != nil {
		return fmt.Errorf("make the request: %w", err)
	}

	answer, err := client.Do(request)
	if err != nil {
		return err
	}

	return answer.Body.Close()
}

// The command sends nothing to a socket in a folder that others can open, where the
// folder's access list is all that keeps them out. This file is also a test of its own,
// which CI runs on Windows.
func TestWorkerFolderOpenToOthers(t *testing.T) {
	t.Parallel()

	folder := ownFolder(t)
	requests := listens(t, folder)

	err := ask(t.Context(), folder)
	if err != nil || requests.Load() != 1 {
		t.Fatalf("in a folder of the worker's own: %d requests, %v", requests.Load(), err)
	}

	folderstest.Open(t, folder) // Ends the test where no list decides.

	err = ask(t.Context(), folder)
	if !errors.Is(err, os.ErrPermission) || requests.Load() != 1 {
		t.Errorf("in a folder that others can open: %d requests, %v", requests.Load(), err)
	}
}
