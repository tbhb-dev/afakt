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

	stop, err := plan.listen(&reports, func(conn net.Conn, op byte) { _, _ = conn.Write([]byte{op}) })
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

	var plan boot

	reports := reportList{}

	folder := filepath.Join(t.TempDir(), "run", "id")
	plan.Socket = filepath.Join(folder, "control")
	plan.Key = make([]byte, control.KeySize)

	closeSocket, err := plan.bind(nil)
	if err != nil {
		t.Fatal(err)
	}

	repair := &socketRepair{
		plan: plan, handle: nil, reporter: &reports, close: closeSocket,
		listening: true, lost: nil,
	}
	defer func() { repair.close() }()

	repair.check(t.Context())

	if len(reports) != 0 {
		t.Fatalf("reports for a socket in place: %+v", reports)
	}

	// The supervisor refuses to make a socket in a folder that others can open.
	err = errors.Join(os.Remove(plan.Socket), os.Chmod(folder, 0o755))
	if err != nil {
		t.Fatal(err)
	}

	for range 10 {
		repair.check(t.Context())
	}

	if len(reports) != 1 {
		t.Fatalf("reports after ten failed repairs: %+v", reports)
	}

	first := reports[0]
	if first.Fault != faults.ControlSocketRemoved || first.State != faults.Handling ||
		first.Subject != "id" || first.Tries != 1 || !strings.Contains(first.LastError, "mode 0700") {
		t.Errorf("the report of the start: %+v", first)
	}

	// Another file at the path isn't the supervisor's socket.
	err = os.WriteFile(plan.Socket, nil, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	repair.check(t.Context())

	if len(reports) != 1 {
		t.Fatalf("reports with another file at the path: %+v", reports)
	}

	err = errors.Join(os.Remove(plan.Socket), os.Chmod(folder, privateDir))
	if err != nil {
		t.Fatal(err)
	}

	repair.check(t.Context())
	repair.check(t.Context())

	if got := reports.states(); !slices.Equal(got, []faults.State{faults.Handling, faults.Ended}) {
		t.Fatalf("the reports after the repair: %+v", reports)
	}

	if ended := reports[1]; ended.Tries != 11 || ended.Since != first.Since {
		t.Errorf("the report of the end: %+v", ended)
	}
}
