// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package watchdog_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/bootstrap/watchdog"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const service = "--service=server"

// manager is a service manager with one process for the server.
type manager struct {
	pid                        int
	broken, refuses            error // What Process, and then Restart and Signal, fail with.
	processes, restarts, dumps int
}

func (m *manager) Process(context.Context, string) (int, error) {
	m.processes++

	return m.pid, m.broken
}

func (m *manager) Restart(_ context.Context, name string) error {
	if name == "server" {
		m.restarts++
	}

	return m.refuses
}

func (m *manager) Signal(ctx context.Context, name string, pid int, signal os.Signal) error {
	// A later end would make the gap to the next check too long for a third miss.
	limit, ok := ctx.Deadline()
	if ok && time.Until(limit) <= 10*time.Second &&
		name == "server" && pid == m.pid && signal == syscall.SIGQUIT {
		m.dumps++
	}

	return m.refuses
}

func health(pid int) string { return fmt.Sprintf(`{"status":"ok","pid":%d}`, pid) }

// serve answers /healthz as told, and everything else like a healthy server.
func serve(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, health(os.Getpid()))
	})
	mux.HandleFunc("GET /healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Location", "/elsewhere")
		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, body)
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return server
}

// check runs the watchdog once, and returns its log.
func check(
	ctx context.Context, server *httptest.Server, folder string, services *manager,
) (string, error) {
	var log strings.Builder

	err := watchdog.Run(ctx, []string{
		service, "--folder", folder, "--address", server.Listener.Addr().String(),
	}, &log, services)

	return log.String(), err
}

// expect runs a check for each of the states. The state before them is last. Only a
// check that finds "restarted" may restart the server, and has to. The same goes for the
// second miss and a stack dump.
func (m *manager) expect(
	t *testing.T, server *httptest.Server, folder, last string, states ...string,
) {
	t.Helper()

	for number, want := range states {
		var record map[string]any

		before, dumps := m.restarts, m.dumps
		log, err := check(t.Context(), server, folder, m)
		//nolint:gosec // The test's own folder.
		data, readErr := os.ReadFile(filepath.Join(folder, "watchdog.json"))
		err = errors.Join(err, readErr, json.Unmarshal(data, &record))

		// Only a change gets into the log.
		logged := strings.Contains(log, `"event":"server-`+want+`"`)
		if err != nil || record["state"] != want || logged != (last != want) ||
			(m.restarts > before) != (want == "restarted") ||
			(m.dumps > dumps) != (want == "silent" && record["misses"] == 2.0) {
			t.Fatalf("check %d of %v: %v, %v\n%s", number, states, record, err, log)
		}

		last = want
	}
}

func TestHang(t *testing.T) {
	t.Parallel()

	folder, good, services := t.TempDir(), health(os.Getpid()), new(manager)
	services.pid = os.Getpid()
	server := serve(t, http.StatusOK, good)
	services.expect(t, server, folder, "", "answers", "answers")

	// So does the answer of a newer server, with a field that this one doesn't know.
	newer := serve(t, http.StatusOK, strings.Replace(good, "{", `{"mode":"safe",`, 1))
	services.expect(t, newer, folder, "answers", "answers")

	// Only a 200 that names a process counts as an answer.
	for _, wrong := range []*httptest.Server{
		serve(t, http.StatusInternalServerError, good),
		serve(t, http.StatusFound, good),
		serve(t, http.StatusOK, health(0)),
		serve(t, http.StatusOK, `{"up":true}`),
		serve(t, http.StatusOK, strings.Repeat(" ", 4<<10)+good),
	} {
		services.expect(t, wrong, folder, "answers", "silent")
		services.expect(t, server, folder, "silent", "answers")
	}

	silent := serve(t, http.StatusInternalServerError, "")
	services.expect(t, silent, folder, "answers", "silent", "silent")

	// A check that a signal cuts short isn't a miss.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := check(ctx, server, folder, services)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a check that was cut short: %v", err)
	}

	// The second time, it hangs within the hour.
	services.expect(t, silent, folder,
		"silent", "restarted", "silent", "silent", "hangs", "hangs")
}

// A process that's stopped or gone never counts as a server that hangs. Nor does a new
// one that hasn't answered yet, because it can be busy with its database.
func TestDown(t *testing.T) {
	t.Parallel()

	process := exec.CommandContext(t.Context(), "sleep", "600")

	err := process.Start()
	if err != nil {
		t.Skip(err) // Windows doesn't have these programs.
	}

	t.Cleanup(func() { _ = errors.Join(process.Process.Kill(), process.Wait()) })

	folder, pid, services := t.TempDir(), process.Process.Pid, new(manager)
	services.pid = pid
	server := serve(t, http.StatusOK, health(pid))
	services.expect(t, server, folder, "", "answers")

	server = serve(t, http.StatusInternalServerError, "")

	//nolint:gosec // This test's own child.
	err = exec.CommandContext(t.Context(), "kill", "-STOP", strconv.Itoa(pid)).Run()
	if err != nil {
		t.Fatal(err)
	}

	// The system may stop the process a moment after the signal.
	for range 100 {
		log, _ := check(t.Context(), server, folder, services)
		if strings.Contains(log, `"event":"server-paused"`) {
			break
		}
	}

	services.expect(t, server, folder, "paused", "paused", "paused", "paused")

	_ = errors.Join(process.Process.Kill(), process.Wait())
	services.pid = os.Getpid() // The new one.

	services.expect(t, server, folder, "paused", "down", "down", "down", "down")

	// It answered, and was gone right after.
	services.expect(t, serve(t, http.StatusOK, health(pid)), folder, "down", "down")
}

// hang returns a server that has missed two checks, the folder with its record, and its
// service manager.
func hang(t *testing.T) (*httptest.Server, string, *manager) {
	t.Helper()

	folder, services := t.TempDir(), new(manager)
	services.pid = os.Getpid()
	services.expect(t, serve(t, http.StatusOK, health(services.pid)), folder, "", "answers")

	server := serve(t, http.StatusInternalServerError, "")
	services.expect(t, server, folder, "answers", "silent", "silent")

	return server, folder, services
}

// Without a restart, the hour isn't used up. With one that failed, it is, because
// nobody knows how far it got.
func TestRestartFails(t *testing.T) {
	t.Parallel()

	server, folder, services := hang(t)

	for _, wrong := range []manager{
		{1, nil, nil, 0, 0, 0}, // It has started another process.
		{0, nil, nil, 0, 0, 0},
		{services.pid, errors.ErrUnsupported, nil, 0, 0, 0},
		{services.pid, nil, errors.ErrUnsupported, 0, 0, 0},
	} {
		log, err := check(t.Context(), server, folder, &wrong)
		if err == nil || (wrong.restarts > 0) != (wrong.refuses != nil) ||
			strings.Contains(log, "server-restarted") {
			t.Errorf("%+v: %v\n%s", wrong, err, log)
		}
	}

	services.expect(t, server, folder, "restarted", "silent", "silent", "hangs")
}

// A full pipe that nobody reads holds up neither the request for a dump nor the restart.
func TestNobodyReadsTheLog(t *testing.T) {
	t.Parallel()

	folder, services := t.TempDir(), new(manager)
	services.pid = os.Getpid()
	services.expect(t, serve(t, http.StatusOK, health(services.pid)), folder, "", "answers")

	reader, log, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = errors.Join(reader.Close(), log.Close()) })

	// No system's pipe holds this much, so this goes on until the test closes the reader.
	go func() { _, _ = log.Write(make([]byte, 1<<20)) }()

	_, err = reader.Read(make([]byte, 1)) // Once it has begun, nothing else gets in.
	if err != nil {
		t.Fatal(err)
	}

	args := []string{
		service, "--folder", folder,
		"--address", serve(t, http.StatusInternalServerError, "").Listener.Addr().String(),
	}
	ended := make(chan error, 1)

	go func() {
		var err error
		for range 3 {
			err = errors.Join(err, watchdog.Run(t.Context(), args, log, services))
		}

		ended <- err
	}()

	select {
	case err := <-ended:
		if err != nil || services.dumps != 1 || services.restarts != 1 {
			t.Errorf("%v, now %+v", err, services)
		}
	case <-time.After(time.Minute): // The limit of one check.
		t.Error("the check waits for its log")

		_ = reader.Close()

		<-ended //nolint:errcheck // Too late, whatever it says.
	}
}

// The second miss asks only the process that hangs for a dump, and the third one restarts
// it even if that failed. The log then names the dump that came after the last answer.
func TestDump(t *testing.T) {
	t.Parallel()

	self, name := os.Getpid(), "server-dump-20261224T050000Z.txt"

	for _, test := range []struct {
		services    manager
		age         time.Duration // Of the dump, at the third miss.
		event, dump string
		calls       int // Of Signal, and of Restart.
	}{
		{manager{self, nil, nil, 0, 0, 0}, 0, "dump-requested", name, 1},
		{manager{self, nil, nil, 0, 0, 0}, time.Hour, "dump-requested", "missing", 1},
		{manager{self, nil, io.EOF, 0, 0, 0}, 0, "dump-request-failed", name, 1},
		{manager{1, nil, nil, 0, 0, 0}, 0, "dump-request-failed", name, 0}, // Another process.
	} {
		folder, services := t.TempDir(), test.services
		services.expect(t, serve(t, http.StatusOK, health(self)), folder, "", "answers")

		server := serve(t, http.StatusInternalServerError, "")
		services.expect(t, server, folder, "answers", "silent")

		second, err := check(t.Context(), server, folder, &services)
		path, written := filepath.Join(folder, name), time.Now().Add(-test.age)
		err = errors.Join(err, os.WriteFile(path, []byte("stacks"), 0o600),
			os.Chtimes(path, written, written))
		third, _ := check(t.Context(), server, folder, &services)

		if err != nil || services.dumps != test.calls || services.restarts != test.calls ||
			!strings.Contains(second, `"event":"`+test.event+`"`) ||
			!strings.Contains(third, `"afakt.server.dump":"`+test.dump+
				`","afakt.server.dump_folder":"the one in --folder"`) {
			t.Errorf("%+v: %v, now %+v\n%s%s", test, err, services, second, third)
		}
	}
}

// After a damaged record, nobody knows when the last restart was.
func TestDamagedRecord(t *testing.T) {
	t.Parallel()

	for _, damaged := range []string{"{", "null", "{}"} {
		server, folder, services := hang(t)

		err := os.WriteFile(filepath.Join(folder, "watchdog.json"), []byte(damaged), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		log, err := check(t.Context(), server, folder, services)
		if err != nil || !strings.Contains(log, `"event":"record-damaged"`) {
			t.Errorf("the record %s: %v\n%s", damaged, err, log)
		}

		answers := serve(t, http.StatusOK, health(services.pid))
		services.expect(t, answers, folder, "down", "answers")
		services.expect(t, server, folder, "answers", "silent", "silent", "hangs")
	}
}

// An unsaved check reports what it saw without a dump or restart.
func TestUnwritableFolder(t *testing.T) {
	t.Parallel()

	t.Run("silent", func(t *testing.T) {
		t.Parallel()

		folder, services := t.TempDir(), new(manager)
		services.pid = os.Getpid()
		services.expect(t, serve(t, http.StatusOK, health(services.pid)), folder, "", "answers")

		server := serve(t, http.StatusInternalServerError, "")
		expectUnsaved(t, server, folder, "silent", 5)
		services.expect(t, server, folder, "answers", "silent")
		expectUnsaved(t, server, folder, "silent", 1) // An unsaved second miss skips the dump.
	})
	t.Run("hangs", func(t *testing.T) {
		t.Parallel()

		server, folder, services := hang(t)
		expectUnsaved(t, server, folder, "hangs", 2)
		services.expect(t, server, folder, "silent", "restarted")
	})
}

func expectUnsaved(t *testing.T, server *httptest.Server, folder, state string, count int) {
	t.Helper()

	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) }) //nolint:gosec // A folder.

	err := os.Chmod(folder, 0o500) //nolint:gosec // As above.
	if err != nil || atomicfile.Create(filepath.Join(folder, "probe")) == nil {
		t.Skipf("this user or system can still write to the folder: %v", err)
	}

	want := map[string]any{
		"level": "WARN", "event": "record-not-saved", "service": "watchdog",
		"msg": "couldn't save the record", "afakt.server.state": state,
		"process.pid": float64(os.Getpid()), "error": syscall.EACCES.Error(),
	}

	for range count {
		var services manager

		services.pid = os.Getpid()
		before := services
		log, err := check(t.Context(), server, folder, &services)

		var entry map[string]any

		decodeErr := json.Unmarshal([]byte(log), &entry)
		delete(entry, "time")

		if !errors.Is(err, os.ErrPermission) || decodeErr != nil ||
			!maps.Equal(entry, want) || strings.Contains(log, ".new-") {
			t.Errorf("unsaved %s: %v, decode: %v\n%s", state, err, decodeErr, log)
		}

		if services != before {
			t.Errorf("unsaved %s called the service manager: %+v", state, services)
		}
	}

	err = os.Chmod(folder, 0o700) //nolint:gosec // A folder.
	if err != nil {
		t.Fatal(err)
	}
}

// While another check runs, a check does nothing, and leaves the new record of the
// other one. A later check removes that if the other one ended halfway.
func TestOtherCheck(t *testing.T) {
	t.Parallel()

	server, folder, services := hang(t)
	old, young := filepath.Join(folder, ".new-1"), filepath.Join(folder, ".new-2")
	past := time.Now().Add(-2 * time.Hour)

	err := errors.Join(
		atomicfile.Create(old),
		atomicfile.Create(young),
		os.Chtimes(old, past, past),
	)
	if err != nil {
		t.Fatal(err)
	}

	// Any lock of another check is enough, also one that others can share.
	lock, err := host.New().TryLock(filepath.Join(folder, "watchdog.json.lock"), files.Shared)
	if err != nil {
		t.Fatal(err)

		return
	}

	log, checkErr := check(t.Context(), server, folder, services)
	_, statErr := os.Stat(old)

	err = errors.Join(checkErr, statErr, lock.Unlock())
	if err != nil || log != "" || services.restarts > 0 {
		t.Errorf("%v, %d restarts\n%s", err, services.restarts, log)
	}

	services.expect(t, server, folder, "silent", "restarted")

	left, _ := filepath.Glob(filepath.Join(folder, ".new-*"))
	if !slices.Equal(left, []string{young}) {
		t.Errorf("left %q, want the young one", left)
	}
}

func TestFailures(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	for _, args := range [][]string{
		{"--unknown"},
		{service, "--address=127.0.0.1:1"},
		{service, "--address=localhost", "--folder=" + folder},
		{service, "--address=127.0.0.1:1", "--folder=" + folder + "/missing"},
	} {
		if watchdog.Run(t.Context(), args, io.Discard, new(manager)) == nil {
			t.Errorf("Run accepted %q", args)
		}
	}
}
