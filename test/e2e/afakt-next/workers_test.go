// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktnext_test starts the built new server and worker, and runs
// `afakt-next worker` against them. A test that starts built programs belongs below
// test/e2e (go-boundaries-009), in a folder with the name of the command that it's
// about, as the tests of the other new programs are.
package afaktnext_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process/processtest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/virtualizationtest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

// listed is what this test reads of a worker in the list.
type listed struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels"`
	Status json.RawMessage   `json:"status"` // It changes with each report's time.
}

// ready returns the status of the worker's one condition.
func (w listed) ready() string {
	var status struct {
		Conditions []struct {
			Status string `json:"status"`
		} `json:"conditions"`
	}

	if json.Unmarshal(w.Status, &status) != nil {
		return ""
	}

	for _, condition := range status.Conditions {
		return condition.Status
	}

	return ""
}

// reportedAt returns when the server got the worker's last report, or the zero time.
func (w listed) reportedAt() time.Time {
	var status struct {
		ReportedAt time.Time `json:"reportedAt"`
	}

	if json.Unmarshal(w.Status, &status) != nil {
		return time.Time{}
	}

	return status.ReportedAt
}

// workerSetup is a real server, and what a real worker and command need to reach it.
type workerSetup struct {
	afakt, home, socket, folder string // The folder is the worker's.
	worker                      string // The worker's program.
	server                      *service
	stdin                       string // What a command reads.
}

// service is a running program. It logs to standard error.
type service struct {
	cmd      *exec.Cmd
	out, log bytes.Buffer
	ended    <-chan error // Gets the result of reading the rest of the log.
}

// start runs the program at path until the test ends, and returns once it listens.
func (s workerSetup) start(
	ctx context.Context, t *testing.T, path string, args ...string,
) (*service, error) {
	t.Helper()

	program := testutil.Binary(t, path)
	started := new(service)
	// Not exec.Command, which the linter refuses for a path in a variable.
	started.cmd = new(exec.Cmd)

	started.cmd.Path, started.cmd.Args = program, append([]string{program}, args...)
	started.cmd.Env = []string{"HOME=" + s.home, "AFAKT_NEXT_CONFIG=" + os.DevNull}
	started.cmd.Stdout = &started.out

	logs, err := started.cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = started.cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	// A program that hangs would keep the test waiting for its log.
	context.AfterFunc(ctx, func() { _ = started.cmd.Process.Kill() })
	t.Cleanup(func() {
		_ = started.cmd.Process.Kill()
		_ = started.cmd.Wait() // It reports the kill, or that the test has waited.
	})

	_, started.ended, err = testutil.AwaitTCP(io.TeeReader(logs, &started.log))

	return started, err
}

// startWithSocket runs a server whose join string leads to its worker API.
func startWithSocket(ctx context.Context, t *testing.T) workerSetup {
	t.Helper()

	var setup workerSetup

	setup.afakt = testutil.Binary(t, os.Getenv("AFAKT_NEXT_TEST_BINARY"))
	setup.home, setup.folder = t.TempDir(), workloadstest.Folder(t)
	setup.worker = os.Getenv("AFAKT_WORKER_NEXT_TEST_BINARY")
	data := workloadstest.Folder(t)
	setup.socket = filepath.Join(data, "server.sock")
	key := filepath.Join(setup.home, "key")

	err := os.WriteFile(key, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	// Something else can take the port between the look for a free one and the start.
	for range 3 {
		port := freePort(ctx, t)

		setup.server, err = setup.start(ctx, t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BINARY"),
			"--data-dir="+data, "--health-address=127.0.0.1:0", "--secrets-key-file="+key,
			"--worker-api-origin=https://127.0.0.1:"+port, "--worker-api-address=127.0.0.1",
			"--worker-api-port="+port, "--workload-api-origin=https://workload.invalid",
			"--workload-api-address=127.0.0.1", "--workload-api-port=0")
		if err == nil {
			return setup
		}
	}

	t.Fatal(err)

	return setup
}

// freePort is a port of this computer that nothing has for now.
func freePort(ctx context.Context, t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return "" // For the nil analyzer.
	}

	_, port, err := net.SplitHostPort(listener.Addr().String())

	err = errors.Join(err, listener.Close())
	if err != nil {
		t.Fatal(err)
	}

	return port
}

// beside copies two programs into one folder, and returns the path of the first copy.
func (s workerSetup) beside(t *testing.T, program, other string) string {
	t.Helper()

	for _, path := range []string{program, other} {
		content, err := os.ReadFile(testutil.Binary(t, path))
		if err != nil {
			t.Fatal(err)
		}

		testutil.WriteProgram(t, filepath.Join(s.home, filepath.Base(path)), content)
	}

	return filepath.Join(s.home, filepath.Base(program))
}

// startWorker runs the worker in its folder.
func (s workerSetup) startWorker(ctx context.Context, t *testing.T, args ...string) *service {
	t.Helper()

	worker, err := s.start(ctx, t, s.worker, append(args,
		"--data-dir="+s.folder, "--health-address=127.0.0.1:0", "--key-in-file")...)
	if err != nil {
		t.Fatal(err)
	}

	return worker
}

// kill ends the program as a crash does.
func (s *service) kill(t *testing.T) {
	t.Helper()

	err := s.cmd.Process.Kill()
	if err != nil {
		t.Error(err)
	}

	err = <-s.ended // The log ends with the program.
	if err != nil {
		t.Error(err)
	}

	err = s.cmd.Wait()
	if err == nil {
		t.Error("the program ended before the kill")
	}
}

// stop stops the program as its service manager does. Only the whole program shows
// what it writes: nothing to standard output, and a log of JSON lines.
func (s *service) stop(t *testing.T) {
	t.Helper()

	processtest.Stop(t, s.cmd.Process)

	err := errors.Join(<-s.ended, s.cmd.Wait())
	if err != nil || s.out.Len() != 0 {
		t.Errorf("%s: %v, standard output: %q", s.cmd.Path, err, &s.out)
	}

	decoder := json.NewDecoder(&s.log)

	for err = nil; err == nil; {
		var line map[string]any

		err = decoder.Decode(&line)
	}

	if !errors.Is(err, io.EOF) {
		t.Errorf("%s: a line isn't JSON: %v", s.cmd.Path, err)
	}
}

// join joins the running worker as a person does, with a new token and the name alpha.
// A removed worker refuses until it has forgotten its server.
func (s workerSetup) join(ctx context.Context, t *testing.T) {
	t.Helper()

	var created struct {
		Token string `json:"token"`
	}

	token := s.afaktOK(ctx, t, "worker", "token", "create", "--json")

	err := json.Unmarshal([]byte(token), &created)
	if err != nil {
		t.Fatal(err)
	}

	s.stdin = created.Token // Other programs can see arguments.

	for {
		status, output := s.command(ctx, t, "worker", "join", "-", "--yes", "--name", "alpha")
		if status == 0 {
			return
		}

		if !strings.Contains(output, "worker-has-server") {
			t.Fatalf("afakt worker join: %d %s", status, output)
		}

		select {
		case <-ctx.Done():
			t.Fatalf("afakt worker join: %d %s (%v)", status, output, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// afaktOK runs a command that has to succeed, and returns what it wrote.
func (s workerSetup) afaktOK(ctx context.Context, t *testing.T, args ...string) string {
	t.Helper()

	status, output := s.command(ctx, t, args...)
	if status != 0 {
		t.Fatalf("afakt %q: %d %s", args, status, output)
	}

	return output
}

// restart kills a worker, starts it again, and returns it as the list has it after a
// report of the new run.
func (s workerSetup) restart(
	ctx context.Context, t *testing.T, name string, worker *service,
) listed {
	t.Helper()

	worker.kill(t)

	before := s.awaitWorker(ctx, t, name, reported)
	s.startWorker(ctx, t)

	// The status also changes without a report, when the last one gets old.
	return s.awaitWorker(ctx, t, name, func(found listed) bool {
		return found.reportedAt().After(before.reportedAt())
	})
}

// command runs afakt as a person on the server's computer does, and returns its status
// and both outputs as one text.
func (s workerSetup) command(ctx context.Context, t *testing.T, args ...string) (int, string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	var output bytes.Buffer

	cmd := new(exec.Cmd)

	cmd.Path, cmd.Args = s.afakt, append([]string{s.afakt, "--socket", s.socket}, args...)
	cmd.Env = []string{"HOME=" + s.home, "AFAKT_NEXT_STORAGE_ASSETS=" + s.folder}
	cmd.Stdin = strings.NewReader(s.stdin)
	cmd.Stdout, cmd.Stderr = &output, &output
	cmd.WaitDelay = time.Second

	err := cmd.Start()
	if err != nil {
		t.Fatalf("afakt %q: %v", args, err)
	}

	stop := context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })
	defer stop()

	err = cmd.Wait()
	if ctx.Err() != nil || errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("afakt %q: %v (%v)\n%s", args, err, ctx.Err(), &output)
	}

	if cmd.ProcessState == nil {
		t.Fatal(err)

		return 0, "" // for nilaway, which doesn't see that Fatal ends the test
	}

	return cmd.ProcessState.ExitCode(), output.String()
}

// list reads the workers as the command writes them.
func (s workerSetup) list(ctx context.Context, t *testing.T) []listed {
	t.Helper()

	var list struct {
		Workers []listed `json:"workers"`
	}

	output := s.afaktOK(ctx, t, "worker", "list", "--json")

	err := json.Unmarshal([]byte(output), &list)
	if err != nil {
		t.Fatalf("afakt worker list: %s %v", output, err)
	}

	return list.Workers
}

// awaitWorker lists the workers until ok says so, and returns the one with this name.
func (s workerSetup) awaitWorker(
	ctx context.Context, t *testing.T, name string, match func(listed) bool,
) listed {
	t.Helper()

	for {
		workers := s.list(ctx, t)
		for _, worker := range workers {
			if worker.Name == name && match(worker) {
				return worker
			}
		}

		select {
		case <-ctx.Done():
			t.Fatalf("no worker %s in time: %+v", name, workers)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// reported says that the server has a report of the worker. From its join to that, the
// server knows only its name.
func reported(found listed) bool {
	return !bytes.Contains(found.Status, []byte("NoReports"))
}

// A worker that joins shows up in the list, on a Mac and on Linux.
func TestWorkerList(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel) // Ends the programs first.

	setup := startWithSocket(ctx, t)
	ready, want, flags := "False", "false (TakesNoLaunchesYet)", []string(nil)

	// Only a Mac's test gets the supervisor. Its worker is ready with the server's
	// link.sock and the supervisor beside it, unless that Mac can't run virtual
	// machines, as GitHub's hosted ones can't.
	if supervisor := os.Getenv("AFAKT_WORKLOAD_NEXT_TEST_BINARY"); supervisor != "" {
		flags = []string{"--link-socket=" + filepath.Join(filepath.Dir(setup.socket), "link.sock")}
		setup.worker = setup.beside(t, setup.worker, supervisor)

		if virtualizationtest.CapableMac(t) {
			ready, want = "True", "true"
		}
	}

	worker := setup.startWorker(ctx, t, flags...)
	setup.join(ctx, t)

	found := setup.awaitWorker(ctx, t, "alpha", reported)

	if got := found.ready(); got != ready {
		t.Errorf("ready = %s, want %s: %+v", got, ready, found)
	}

	status, table := setup.command(ctx, t, "worker", "list")
	if status != 0 || !strings.Contains(table, "LAST REPORT") ||
		!strings.Contains(table, "alpha") || !strings.Contains(table, want) {
		t.Errorf("table: %d %s", status, table)
	}

	worker.stop(t)
	setup.server.stop(t)
}

// The labels and the cordon of a person show in the list, also after a restart of the
// worker.
func TestWorkerLabel(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel) // Ends the programs first.

	setup := startWithSocket(ctx, t)
	worker := setup.startWorker(ctx, t)
	setup.join(ctx, t)

	first := setup.awaitWorker(ctx, t, "alpha", reported)

	setup.afaktOK(ctx, t, "worker", "label", "alpha", "network=home", "room=study")

	if got := setup.awaitWorker(ctx, t, "alpha", reported).Labels["room"]; got != "study" {
		t.Errorf("room = %q, want study", got)
	}

	setup.afaktOK(ctx, t, "worker", "label", "alpha", "room-", "floor=")

	want := maps.Clone(first.Labels)
	want["network"], want["floor"] = "home", ""

	if table := setup.afaktOK(ctx, t, "worker", "list"); !strings.Contains(table, "network=home") ||
		strings.Contains(table, "room=") {
		t.Errorf("table: %s", table)
	}

	setup.afaktOK(ctx, t, "worker", "cordon", "alpha")
	setup.wantCordoned(ctx, t)

	found := setup.restart(ctx, t, "alpha", worker)
	if found.ID != first.ID || !maps.Equal(found.Labels, want) {
		t.Errorf("after a restart: %+v, want %v", found, want)
	}

	setup.wantCordoned(ctx, t)
	setup.afaktOK(ctx, t, "worker", "uncordon", "alpha")

	if table := setup.afaktOK(ctx, t, "worker", "list"); strings.Contains(table, "cordoned") {
		t.Errorf("after uncordon: %s", table)
	}
}

// wantCordoned fails the test unless the list shows a closed worker.
func (s workerSetup) wantCordoned(ctx context.Context, t *testing.T) {
	t.Helper()

	if table := s.afaktOK(ctx, t, "worker", "list"); !strings.Contains(table, "cordoned") {
		t.Errorf("table without a cordon: %s", table)
	}
}

// remove checks that a preview or removal names the worker it applies to.
func (s workerSetup) remove(ctx context.Context, t *testing.T, worker listed, flags ...string) {
	t.Helper()

	args := append([]string{"worker", "remove", worker.Name}, flags...)

	output := s.afaktOK(ctx, t, args...)
	if !strings.Contains(output, worker.ID) {
		t.Fatalf("afakt %q did not name %s: %s", args, worker.ID, output)
	}
}

// A running worker that a person removes waits for a join with a new token.
// It comes back under the same name with a new ID and its own labels.
func TestWorkerRemove(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)

	setup := startWithSocket(ctx, t)
	setup.startWorker(ctx, t)
	setup.join(ctx, t)

	first := setup.awaitWorker(ctx, t, "alpha", reported)
	setup.afaktOK(ctx, t, "worker", "label", "alpha", "network=home")

	setup.remove(ctx, t, first, "--dry-run")

	if workers := setup.list(ctx, t); len(workers) != 1 || workers[0].ID != first.ID ||
		workers[0].Labels["network"] != "home" {
		t.Fatalf("after the dry run: %+v", workers)
	}

	setup.remove(ctx, t, first)

	if workers := setup.list(ctx, t); len(workers) != 0 {
		t.Fatalf("after the removal: %+v", workers)
	}

	setup.join(ctx, t)
	again := setup.awaitWorker(ctx, t, "alpha", reported)

	if again.ID == first.ID {
		t.Errorf("the worker reused its removed ID %s", first.ID)
	}

	if !maps.Equal(again.Labels, first.Labels) || len(again.Labels) != 3 {
		t.Errorf("labels after a removal: %v, want %v", again.Labels, first.Labels)
	}

	status, output := setup.command(ctx, t, "worker", "remove", "gone")
	if status != 1 || !strings.Contains(output, "worker-not-found") {
		t.Errorf("an unknown name: %d %s", status, output)
	}
}
