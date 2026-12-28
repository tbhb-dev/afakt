// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise private supervisor state.

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/support/faults"
)

func TestSupervisorLog(t *testing.T) {
	t.Parallel()

	var handle guest

	handle.dir = t.TempDir()
	handle.logPath = filepath.Join(handle.dir, "supervisor.log")

	for _, message := range []string{"first\n", "second\n"} {
		log, err := handle.openSupervisorLog()
		if err != nil {
			t.Fatal(err)
		}

		_, err = log.WriteString(message)
		closeErr := log.Close()

		if err != nil || closeErr != nil {
			t.Fatal(errors.Join(err, closeErr))
		}
	}

	path := filepath.Join(handle.dir, "supervisor.log")
	//nolint:gosec // The path is inside the test temporary directory.
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "first\nsecond\n" {
		t.Fatalf("supervisor log: %q, %v", data, err)
	}

	info, err := os.Stat(path)
	if err != nil || info == nil || info.Mode().Perm() != privateFile {
		t.Fatalf("log permissions: %v, %v", info, err)
	}
}

func TestSupervisorLogRefusesSymlink(t *testing.T) {
	t.Parallel()

	var handle guest

	handle.dir = t.TempDir()
	handle.logPath = filepath.Join(handle.dir, "supervisor.log")
	target := filepath.Join(t.TempDir(), "target")

	err := os.WriteFile(target, nil, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Symlink(target, filepath.Join(handle.dir, "supervisor.log"))
	if err != nil {
		t.Fatal(err)
	}

	log, err := handle.openSupervisorLog()
	if log != nil {
		_ = log.Close()
	}

	if err == nil {
		t.Fatal("expected symlink refusal")
	}
}

func TestRestoreControlSocket(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keep the test path short under Bazel.

	var plan boot

	plan.Socket = t.TempDir() + "/.state/afakt/run/id/control"
	plan.Key = make([]byte, control.KeySize)

	reports := reportList{}

	stop, err := plan.listen(
		&reports,
		func(conn net.Conn, op byte) { _, _ = conn.Write([]byte{op}) },
	)
	if err != nil {
		t.Fatal(err)
	}

	stop = sync.OnceFunc(stop)
	defer stop()

	info, err := os.Stat(filepath.Join(filepath.Dir(plan.Socket), "..", ".."))
	if err != nil || info.Mode().Perm() != privateDir {
		t.Fatalf("fresh state parent: %v, %v", info, err)
	}

	err = os.RemoveAll(filepath.Dir(plan.Socket))
	if err != nil {
		t.Fatal(err)
	}

	var handle guest

	handle.socket, handle.key = plan.Socket, plan.Key

	ctx, cancel := context.WithTimeout(t.Context(), stopLimit)
	defer cancel()

	conn, err := handle.askStop(ctx, 'K')
	if err != nil || conn == nil {
		t.Fatal(err)

		return
	}

	_ = conn.Close()

	stop() // The reports are complete once the repair has ended.

	if got := reports.states(); !slices.Equal(got, []faults.State{faults.Handling, faults.Ended}) {
		t.Errorf("the reports of a repaired socket: %+v", reports)
	}
}

// reportList keeps the reports that it gets, in their order.
type reportList []faults.Report

func (l *reportList) Report(_ context.Context, report faults.Report) { *l = append(*l, report) }

func (l *reportList) states() []faults.State {
	states := make([]faults.State, 0, len(*l))
	for _, report := range *l {
		states = append(states, report.State)
	}

	return states
}

// A repair that fails for ten checks, which are ten seconds of the supervisor, leaves
// one report, and the repair that works leaves one more.
func TestControlSocketReports(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keep the test path short under Bazel.

	reports := reportList{}
	repair := newRepair(t, &reports)
	socket := repair.plan.Socket
	folder := filepath.Dir(socket)

	repair.check()
	wantStates(t, reports) // The socket is in place.

	// The supervisor refuses to make a socket in a folder that's a link.
	requireNoError(t, errors.Join(os.RemoveAll(folder), os.Symlink(t.TempDir(), folder)))

	for range 10 {
		repair.check()
	}

	wantStates(t, reports, faults.Handling)

	first := reports[0]
	if first.Fault != faults.ControlSocketRemoved || first.Subject != "id" ||
		first.Tries != 1 || !strings.Contains(first.LastError, "open folder") {
		t.Errorf("the report of the start: %+v", first)
	}

	// Another file at the path isn't the supervisor's socket.
	requireNoError(t, os.WriteFile(socket, nil, privateFile))
	repair.check()
	wantStates(t, reports, faults.Handling)

	requireNoError(t, errors.Join(os.Remove(socket), os.Remove(folder)))
	repair.check()
	repair.check()
	wantStates(t, reports, faults.Handling, faults.Ended)

	if ended := reports[1]; ended.Tries != 11 || ended.Since != first.Since {
		t.Errorf("the report of the end: %+v", ended)
	}
}

// newRepair opens a control socket, as a supervisor does, that reports to reporter.
func newRepair(t *testing.T, reporter faults.Reporter) *socketRepair {
	t.Helper()

	var plan boot

	plan.Socket = filepath.Join(t.TempDir(), "run", "id", "control")
	plan.Key = make([]byte, control.KeySize)

	closeSocket, err := plan.bind(nil)
	requireNoError(t, err)

	repair := &socketRepair{
		plan: plan, handle: nil, reporter: reporter, close: closeSocket,
		listening: true, lost: nil,
	}
	t.Cleanup(func() { repair.close() })

	return repair
}

func requireNoError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func wantStates(t *testing.T, reports reportList, want ...faults.State) {
	t.Helper()

	if !slices.Equal(reports.states(), want) {
		t.Fatalf("got the reports %+v, want the states %v", reports, want)
	}
}
