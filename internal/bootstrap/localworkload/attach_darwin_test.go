// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Share the private provider setup.

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const silentID = "silent"

// silentSupervisor holds the owner lock of a running workload. It never answers
// a health check, and ends when it's told to stop. The channel closes then.
func silentSupervisor(t *testing.T) <-chan struct{} {
	t.Helper()

	check := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}

	// t.TempDir is too long for a socket address under Bazel.
	assets, err := os.MkdirTemp("/tmp", "att") //nolint:usetesting // See above.
	check(err)
	t.Cleanup(func() { _ = os.RemoveAll(assets) })
	t.Setenv("AFAKT_STORAGE_ASSETS", assets)

	local, err := provider(t.Context())
	check(err)

	dir := local.Folder(silentID)
	check(os.MkdirAll(dir, 0o700))

	var spec workload.WorkloadSpec

	record := struct {
		Managed bool
		Assets  string
		Spec    workload.WorkloadSpec
		Key     []byte
	}{Managed: false, Assets: assets, Spec: spec, Key: make([]byte, 32)}
	record.Spec.Labels = map[string]string{workloadLabel: silentID}

	//nolint:musttag // The private launch schema of the supervisor.
	data, err := json.Marshal(record)
	check(err)
	check(os.WriteFile(filepath.Join(dir, "spec"), data, 0o600))

	//nolint:gosec // The test's own directory.
	lock, err := os.OpenFile(filepath.Join(dir, "owner"), os.O_CREATE|os.O_RDWR, 0o600)
	check(err)
	check(unix.Flock(int(lock.Fd()), unix.LOCK_EX))

	address := filepath.Join(dir, "control")
	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", address)
	check(err)

	ended := make(chan struct{})
	end := sync.OnceFunc(func() { _ = lock.Close(); close(ended) })

	t.Cleanup(func() { _ = listener.Close(); end() })

	go func() {
		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			go serveSilently(conn, end)
		}
	}()

	return ended
}

// serveSilently accepts a stop, and reads any other request without a reply.
func serveSilently(conn net.Conn, end func()) {
	defer func() { _ = conn.Close() }()

	var request [33]byte // The key and the operation.

	_, err := io.ReadFull(conn, request[:])
	if err != nil {
		return
	}

	if request[32] == 'K' {
		_, _ = conn.Write(request[32:])

		end()

		return
	}

	_, _ = io.Copy(io.Discard, conn)
}

// exec and shell give up on a guest that doesn't answer after answerWait, say
// that the workload runs, and leave it. delete then ends it at once.
//
//nolint:paralleltest // Sets the environment.
func TestSilentWorkload(t *testing.T) {
	ended := silentSupervisor(t)

	var workloads Workloads

	_, execErr := workloads.Exec(t.Context(), silentID, []string{"/bin/true"}, nil,
		io.Discard, io.Discard)
	_, shellErr := workloads.Shell(t.Context(), silentID, "", nil, io.Discard, io.Discard)

	for _, err := range []error{execErr, shellErr} {
		if err == nil || !strings.Contains(err.Error(), "is running and doesn't answer") {
			t.Fatal(err)
		}
	}

	select {
	case <-ended:
		t.Fatal("a command stopped the workload")
	default:
	}

	start := time.Now()

	err := workloads.Delete(t.Context(), silentID)
	if err != nil || time.Since(start) > 5*time.Second {
		t.Fatalf("delete after %v: %v", time.Since(start), err)
	}

	<-ended
}
