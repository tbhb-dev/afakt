// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/local"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

func managedOnly(state string, failure error) local.Server {
	var server local.Server

	server.Folders = func(context.Context) (folders.Folders, error) {
		var paths folders.Folders

		paths.State = state

		return paths, failure
	}

	return server
}

func TestUnavailable(t *testing.T) {
	t.Parallel()

	got, want := local.Unavailable(), osdrivers.CheckWorkloads()
	if (got == nil) != (want == nil) {
		t.Fatalf("Unavailable() = %v, want %v", got, want)
	}
}

func TestServer(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	server := managedOnly(state, nil)
	empty := filepath.Join(state, "empty")
	old := time.Now().Add(-time.Minute)

	err := os.Mkdir(empty, 0o700)
	if err == nil {
		err = os.Chtimes(empty, old, old)
	}

	if err != nil {
		t.Fatal(err)
	}

	found := server.Scan(t.Context())
	locks, held := server.Held(t.Context())

	if len(found.Starts) != 0 || len(found.Unread) != 1 || held != nil || locks.Unread == nil {
		t.Errorf("scan %+v, held %+v, %v", found, locks, held)
	}

	refuses(t, server, empty)
}

func TestServerWithoutFolders(t *testing.T) {
	t.Parallel()

	for name, server := range map[string]local.Server{
		"no folders":        managedOnly(t.TempDir(), os.ErrInvalid),
		"no managed folder": managedOnly("", nil),
	} {
		found := server.Scan(t.Context())
		if len(found.Unread) != 1 {
			t.Errorf("%s: %+v", name, found)
		}

		refuses(t, server, t.TempDir())
	}
}

func mustOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestOpenOutput(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	server := managedOnly(state, nil)

	var intent workloads.Intent

	intent.StartID = "workload_start_01kc000000e008000000000001"
	intent.WorkerID = "worker_01kc000000e0080000000000"
	intent.WorkloadID, intent.Reservation = "output-workload", 2
	mustOK(t, server.Intend(t.Context(), intent))

	start := server.Scan(t.Context()).Starts[0]
	mustOK(t, os.WriteFile(filepath.Join(start.Dir, "stdout"), []byte("from the guest"), 0o600))

	file, err := server.OpenOutput(t.Context(), start, workloads.Stdout)
	if err != nil || file == nil {
		t.Fatalf("open output: %v", err)

		return
	}

	data, err := io.ReadAll(file)
	mustOK(t, errors.Join(err, file.Close()))

	if string(data) != "from the guest" {
		t.Fatalf("output = %q", data)
	}

	checkUnavailableOutput(t, server, start)
}

func checkUnavailableOutput(t *testing.T, server local.Server, start workloads.Folder) {
	t.Helper()

	file, err := server.OpenOutput(t.Context(), start, workloads.Stderr)
	if file != nil {
		_ = file.Close()
	}

	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing output: %v", err)
	}

	mustOK(t, os.Mkdir(filepath.Join(start.Dir, "stderr"), 0o700))

	file, err = server.OpenOutput(t.Context(), start, workloads.Stderr)
	if file != nil {
		_ = file.Close()
	}

	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("directory in place of output: %v", err)
	}

	start.Gone = false

	file, err = server.OpenOutput(t.Context(), start, workloads.Stdout)
	if file != nil {
		_ = file.Close()
	}

	if err == nil {
		t.Error("opened output while the supervisor could still write it")
	}
}

func TestServerRoundTrip(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	server := managedOnly(state, nil)

	var intent workloads.Intent

	intent.StartID = "workload_start_01kc000000e008000000000001"
	intent.WorkerID = "worker_01kc000000e008000000000001"
	intent.WorkloadID = "one"
	intent.Reservation = 2
	intent.Image = "example.test/tools@sha256:0000000000000000000000000000000000000000000000000000000000000000"
	intent.VCPUs = 1
	intent.Memory = "1GiB"

	mustOK(t, server.Intend(t.Context(), intent))

	locks, err := server.Held(t.Context())
	if err != nil || len(locks.Held) != 1 || locks.Held[0] != "one" {
		t.Fatalf("held %+v, %v", locks, err)
	}

	start := server.Scan(t.Context()).Starts[0]

	mustOK(t, server.Input(t.Context(), start, []byte("hello")))
	mustOK(t, server.DropInput(t.Context(), start))

	var answer workloads.ClaimAnswer

	answer.Receipt.Control, answer.Receipt.Run = 1, 1
	answer.Receipt.ClaimedAt = time.Now().UTC().Round(0)
	answer.Receipt.Command = []string{"true"}

	mustOK(t, server.Received(t.Context(), start, answer))
	mustOK(t, server.Cause(t.Context(), start, workloads.Cause{
		Reason: workloads.StoppedReason,
		At:     time.Now().UTC().Round(0),
		Grace:  time.Second,
	}))

	start = server.Scan(t.Context()).Starts[0]

	mustOK(t, server.Stop(t.Context(), start))
	mustOK(t, server.Clean(t.Context(), start))
	mustOK(t, server.Answered(t.Context(), start, domain.EndedAnswer))

	locks, err = server.Held(t.Context())
	if err != nil || len(locks.Held) != 0 {
		t.Fatalf("after answer: held %+v, %v", locks, err)
	}
}

func refuses(t *testing.T, server local.Server, dir string) {
	t.Helper()

	var start workloads.Folder

	start.Dir = dir

	var (
		needs  workloads.Preparation
		intent workloads.Intent
		answer workloads.ClaimAnswer
		cause  workloads.Cause
	)

	for name, err := range map[string]error{
		"clean":    server.Clean(t.Context(), start),
		"answered": server.Answered(t.Context(), start, domain.EndedAnswer),
		"prepare":  server.Prepare(t.Context(), needs, func(int64) {}),
		"intend":   server.Intend(t.Context(), intent),
		"received": server.Received(t.Context(), start, answer),
		"cause":    server.Cause(t.Context(), start, cause),
		"input":    server.Input(t.Context(), start, nil),
		"drop":     server.DropInput(t.Context(), start),
		"boot":     server.Boot(t.Context(), start, nil),
		"stop":     server.Stop(t.Context(), start),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
