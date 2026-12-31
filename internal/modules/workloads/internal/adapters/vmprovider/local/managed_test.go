// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/local"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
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
	locks, held := app.FolderSlot{Folders: server}.Held(t.Context())

	if len(found.Instances) != 0 || len(found.Unread) != 1 || held != nil || locks.Unread == nil {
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

		left, err := server.Delete(t.Context(), "workload")
		if left != nil || err == nil {
			t.Errorf("%s: deleted: %+v, %v", name, left, err)
		}
	}
}

func mustOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// outputInstance is the instance of the tests of output.
const outputInstance = "workload_instance_01kc000000e008000000000001"

func TestOpenOutput(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	server := managedOnly(state, nil)

	var intent workloads.Intent

	intent.InstanceID = outputInstance
	intent.WorkerID = "worker_01kc000000e0080000000000"
	intent.WorkloadID, intent.Reservation = "output-workload", 2
	mustOK(t, server.Intend(t.Context(), intent))

	instance := server.Scan(t.Context()).Instances[0]
	instance.Gone, instance.Held = false, true // Its supervisor may still write more.
	mustOK(t, os.WriteFile(filepath.Join(instance.Dir, "stdout"), []byte("from the guest"), 0o600))

	file, err := server.OpenOutput(t.Context(), instance, workloads.Stdout)
	if err != nil || file == nil {
		t.Fatalf("open output: %v", err)

		return
	}

	data, err := io.ReadAll(file)
	mustOK(t, errors.Join(err, file.Close()))

	if string(data) != "from the guest" {
		t.Fatalf("output = %q", data)
	}

	checkUnavailableOutput(t, server, instance)
}

func checkUnavailableOutput(t *testing.T, server local.Server, instance workloads.Folder) {
	t.Helper()

	file, err := server.OpenOutput(t.Context(), instance, workloads.Stderr)
	if file != nil {
		_ = file.Close()
	}

	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing output: %v", err)
	}

	mustOK(t, os.Mkdir(filepath.Join(instance.Dir, "stderr"), 0o700))

	file, err = server.OpenOutput(t.Context(), instance, workloads.Stderr)
	if file != nil {
		_ = file.Close()
	}

	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("directory in place of output: %v", err)
	}

	file, err = server.OpenOutput(t.Context(), instance, workloads.Stream("Other"))
	if file != nil {
		_ = file.Close()
	}

	if err == nil {
		t.Error("opened a stream that doesn't exist")
	}
}

// Safety: the sizes of the parts that went last, so that a later worker sends the
// same ones, and a folder gives them only for its own instance.
func TestPartsLast(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	server := managedOnly(state, nil)

	var intent workloads.Intent

	intent.InstanceID = outputInstance
	intent.WorkerID = "worker_01kc000000e0080000000000"
	intent.WorkloadID, intent.Reservation = "output-workload", 2
	mustOK(t, server.Intend(t.Context(), intent))

	instance := server.Scan(t.Context()).Instances[0]

	none, err := server.Parts(t.Context(), instance, workloads.Stdout)
	if err != nil || len(none) != 0 {
		t.Fatalf("parts before any: %v, %v", none, err)
	}

	mustOK(t, server.KeepParts(t.Context(), instance, workloads.Stdout, []int64{3}))
	mustOK(t, server.KeepParts(t.Context(), instance, workloads.Stdout, []int64{3, 7}))

	later := managedOnly(state, nil)
	stdout, outErr := later.Parts(t.Context(), instance, workloads.Stdout)
	stderr, errErr := later.Parts(t.Context(), instance, workloads.Stderr)
	mustOK(t, errors.Join(outErr, errErr))

	if !slices.Equal(stdout, []int64{3, 7}) || len(stderr) != 0 {
		t.Errorf("parts = %v and %v", stdout, stderr)
	}

	other := instance
	other.Reservation++

	_, err = later.Parts(t.Context(), other, workloads.Stdout)
	keep := later.KeepParts(t.Context(), other, workloads.Stdout, []int64{1})

	if err == nil || keep == nil {
		t.Errorf("another instance got the parts: %v, %v", err, keep)
	}

	mustOK(t, later.KeepParts(t.Context(), instance, workloads.Stderr, []int64{1 << 30}))

	_, err = later.Parts(t.Context(), instance, workloads.Stderr)
	if err == nil {
		t.Error("read a part larger than any")
	}

	_, err = later.Parts(t.Context(), instance, workloads.Stream("Other"))
	keep = later.KeepParts(t.Context(), instance, workloads.Stream("Other"), nil)

	if err == nil || keep == nil {
		t.Errorf("parts of a stream that doesn't exist: %v, %v", err, keep)
	}
}

func TestServerRoundTrip(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	server := managedOnly(state, nil)

	var intent workloads.Intent

	intent.InstanceID = outputInstance
	intent.WorkerID = "worker_01kc000000e008000000000001"
	intent.WorkloadID = "one"
	intent.Reservation = 2
	intent.Image = "example.test/tools@sha256:0000000000000000000000000000000000000000000000000000000000000000"
	intent.VCPUs = 1
	intent.Memory = "1GiB"

	mustOK(t, server.Intend(t.Context(), intent))

	slot := app.FolderSlot{Folders: server}

	locks, err := slot.Held(t.Context())
	if err != nil || len(locks.Held) != 1 || locks.Held[0] != "one" {
		t.Fatalf("held %+v, %v", locks, err)
	}

	instance := server.Scan(t.Context()).Instances[0]

	mustOK(t, server.Input(t.Context(), instance, []byte("hello")))
	mustOK(t, server.DropInput(t.Context(), instance))

	var answer workloads.ClaimAnswer

	answer.Receipt.Control, answer.Receipt.Run = 1, 1
	answer.Receipt.ClaimedAt = time.Now().UTC().Round(0)
	answer.Receipt.Command = []string{"true"}

	mustOK(t, server.Received(t.Context(), instance, answer))
	mustOK(t, server.Cause(t.Context(), instance, workloads.Cause{
		Reason: workloads.StoppedReason,
		At:     time.Now().UTC().Round(0),
		Grace:  time.Second,
	}))

	instance = server.Scan(t.Context()).Instances[0]

	mustOK(t, server.Stop(t.Context(), instance))
	mustOK(t, server.Clean(t.Context(), instance))
	mustOK(t, server.Answered(t.Context(), instance, domain.EndedAnswer))

	locks, err = slot.Held(t.Context())
	if err != nil || len(locks.Held) != 0 {
		t.Fatalf("after answer: held %+v, %v", locks, err)
	}
}

func refuses(t *testing.T, server local.Server, dir string) {
	t.Helper()

	var instance workloads.Folder

	instance.Dir = dir

	var (
		needs  workloads.Preparation
		intent workloads.Intent
		answer workloads.ClaimAnswer
		cause  workloads.Cause
	)

	for name, err := range map[string]error{
		"clean":    server.Clean(t.Context(), instance),
		"answered": server.Answered(t.Context(), instance, domain.EndedAnswer),
		"prepare":  server.Prepare(t.Context(), needs, func(int64) {}),
		"intend":   server.Intend(t.Context(), intent),
		"received": server.Received(t.Context(), instance, answer),
		"cause":    server.Cause(t.Context(), instance, cause),
		"input":    server.Input(t.Context(), instance, nil),
		"drop":     server.DropInput(t.Context(), instance),
		"boot":     server.Boot(t.Context(), instance, 1, nil),
		"stop":     server.Stop(t.Context(), instance),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestServerDeletes(t *testing.T) {
	t.Parallel()

	left, err := managedOnly(t.TempDir(), nil).Delete(t.Context(), "a workload without files")
	if left != nil || err != nil {
		t.Errorf("left %+v, %v", left, err)
	}
}
