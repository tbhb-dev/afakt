// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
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

// The command sends nothing to a socket in a folder that others can open, where the
// folder's access list is all that keeps them out. This file is also a test of its own,
// which CI runs on Windows.
func TestWorkerFolderOpenToOthers(t *testing.T) {
	t.Parallel()

	// A test's own folder is too long for a socket. Windows may have no /tmp yet.
	root, err := filepath.Abs("/tmp")
	if err == nil {
		err = os.MkdirAll(root, 0o700)
	}

	if err != nil {
		t.Fatal(err)
	}

	parent, err := os.MkdirTemp(root, "o") //nolint:usetesting // It has to be short.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(parent) })

	folder := filepath.Join(parent, "w")

	err = folders.PrepareDirectory(folder) // As a worker makes its folder.
	if err != nil {
		t.Fatal(err)
	}

	var requests atomic.Int32

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix",
		filepath.Join(folder, workloads.WorkerSocket))
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	ask := func(ctx context.Context) error {
		client, err := worker(folder)
		if err != nil {
			return err
		}

		request, err := http.NewRequestWithContext(ctx, http.MethodGet, client.URL(), http.NoBody)
		if err != nil {
			return err
		}

		answer, err := client.Do(request)
		if err != nil {
			return err
		}

		return answer.Body.Close()
	}

	err = ask(t.Context())
	if err != nil || requests.Load() != 1 {
		t.Fatalf("in a folder of the worker's own: %d requests, %v", requests.Load(), err)
	}

	folderstest.Open(t, folder) // Ends the test where no list decides.

	err = ask(t.Context())
	if !errors.Is(err, os.ErrPermission) || requests.Load() != 1 {
		t.Errorf("in a folder that others can open: %d requests, %v", requests.Load(), err)
	}
}
