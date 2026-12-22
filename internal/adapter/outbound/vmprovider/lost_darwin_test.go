// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Write the private folder records.

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// localFolder makes the folder of the workload "one". The returned function
// drops the owner lock, as a supervisor's end does.
func localFolder(t *testing.T) (Provider, func()) {
	t.Helper()

	check := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}

	// t.TempDir is too long for a socket address under Bazel.
	state, err := os.MkdirTemp("/tmp", "lost") //nolint:usetesting // See above.
	check(err)
	t.Cleanup(func() { _ = os.RemoveAll(state) })

	var provider Provider

	provider.State = state
	dir := provider.Folder("one")
	check(os.Mkdir(dir, privateDir))

	//nolint:gosec // The owner lock is inside the test directory.
	lock, err := os.OpenFile(filepath.Join(dir, "owner"), os.O_CREATE|os.O_RDWR, privateFile)
	check(err)
	t.Cleanup(func() { _ = lock.Close() })
	check(unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB))

	var record boot

	record.Key = make([]byte, keySize)
	record.Spec.Labels = map[string]string{idLabel: "one"}

	check(writeBoot(dir, record))
	check(os.WriteFile(filepath.Join(dir, workDisk), []byte("data"), privateFile))

	return provider, func() { check(unix.Flock(int(lock.Fd()), unix.LOCK_UN)) }
}

// Only a lost workload is discarded, and asking about one removes nothing.
func TestDiscard(t *testing.T) {
	t.Parallel()

	provider, end := localFolder(t)
	disk := filepath.Join(provider.Folder("one"), workDisk)

	running, err := provider.Lost("one")
	held := provider.Discard("one")

	if running || err != nil || !errors.Is(held, errHeld) {
		t.Fatalf("running: %v, %v, %v", running, err, held)
	}

	end()

	lost, err := provider.Lost("one")
	_, statErr := os.Stat(disk)

	if !lost || errors.Join(err, statErr) != nil {
		t.Fatalf("lost: %v, %v, %v", lost, err, statErr)
	}

	err = provider.Discard("one")
	_, unknown := provider.Lost("one")

	if err != nil || !errors.Is(unknown, os.ErrNotExist) {
		t.Fatalf("discarded: %v, %v", err, unknown)
	}
}

// acceptStop answers one request as a supervisor does, then ends.
func acceptStop(listener net.Listener, end func()) {
	conn, err := listener.Accept()
	if err != nil {
		return
	}

	request := make([]byte, keySize+1)
	_, _ = io.ReadFull(conn, request)
	_, _ = conn.Write(request[keySize:])
	_ = conn.Close()

	end()
}

// A crash leaves the folder of an adopted guest, and a stop removes it.
func TestAdopt(t *testing.T) {
	t.Parallel()

	for name, stop := range map[string]bool{"crash": false, "stop": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkAdopted(t, stop)
		})
	}
}

func checkAdopted(t *testing.T, stop bool) {
	t.Helper()

	provider, end := localFolder(t)
	dir := provider.Folder("one")

	listener, err := net.ListenUnix("unix",
		&net.UnixAddr{Name: filepath.Join(dir, "control"), Net: "unix"})
	if err != nil || listener == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = listener.Close() })

	adopted, err := provider.Adopt("one")
	handle, ok := adopted.(*guest)

	if err != nil || !ok {
		t.Fatal(err)

		return
	}

	if stop {
		go acceptStop(listener, end)

		err = handle.Kill(t.Context())
	} else {
		end()
	}

	if err != nil || !handle.exited(stopLimit) {
		t.Fatalf("the guest didn't end: %v", err)
	}

	_, statErr := os.Stat(dir)
	_, again := provider.Adopt("one")

	if errors.Is(statErr, os.ErrNotExist) != stop || !errors.Is(again, workload.ErrStopped) {
		t.Fatalf("folder: %v, adopt again: %v", statErr, again)
	}
}
