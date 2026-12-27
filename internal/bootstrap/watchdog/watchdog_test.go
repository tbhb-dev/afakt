// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package watchdog_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/watchdogrecord"
	"go.tbhb.dev/afakt/internal/bootstrap/watchdog"
	"go.tbhb.dev/afakt/internal/driver/service"
)

const serverName = "server"

// manager is a service manager with one process for the server.
type manager struct {
	service.Unsupported

	pid                        int
	broken, refuses            error // What Process, and then Restart and RequestDump, fail with.
	processes, restarts, dumps int
}

// managing returns a service manager with this process, and with the failures.
func managing(pid int, broken, refuses error) manager {
	return manager{service.Unsupported{}, pid, broken, refuses, 0, 0, 0}
}

func (m *manager) Process(context.Context, string) (int, error) {
	m.processes++

	return m.pid, m.broken
}

func (m *manager) Restart(_ context.Context, name string) error {
	if name == serverName {
		m.restarts++
	}

	return m.refuses
}

func (m *manager) RequestDump(ctx context.Context, name string, pid int) error {
	// A later end would make the gap to the next check too long for a third miss.
	limit, ok := ctx.Deadline()
	if ok && time.Until(limit) <= 10*time.Second && name == serverName && pid == m.pid {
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

func options(server *httptest.Server, folder string) watchdog.Options {
	address := netip.MustParseAddrPort(server.Listener.Addr().String())

	return watchdog.Options{Service: serverName, Server: address, Folder: folder}
}

// check runs the watchdog once, and returns its log.
func check(
	ctx context.Context, server *httptest.Server, folder string, services *manager,
) (string, error) {
	var log strings.Builder

	err := watchdog.Run(ctx, options(server, folder),
		slog.New(slog.NewJSONHandler(&log, nil)), services)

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
		managing(1, nil, nil), // It has started another process.
		managing(0, nil, nil),
		managing(services.pid, errors.ErrUnsupported, nil),
		managing(services.pid, nil, errors.ErrUnsupported),
	} {
		log, err := check(t.Context(), server, folder, &wrong)
		if err == nil || (wrong.restarts > 0) != (wrong.refuses != nil) ||
			strings.Contains(log, "server-restarted") {
			t.Errorf("%+v: %v\n%s", wrong, err, log)
		}
	}

	services.expect(t, server, folder, "restarted", "silent", "silent", "hangs")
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
		calls       int // Of RequestDump, and of Restart.
	}{
		{managing(self, nil, nil), 0, "dump-requested", name, 1},
		{managing(self, nil, nil), time.Hour, "dump-requested", "missing", 1},
		{managing(self, nil, io.EOF), 0, "dump-request-failed", name, 1},
		{managing(1, nil, nil), 0, "dump-request-failed", name, 0}, // Another process.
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
	if err != nil || os.WriteFile(filepath.Join(folder, "probe"), nil, 0o600) == nil {
		t.Skipf("this user or system can still write to the folder: %v", err)
	}

	want := map[string]any{
		"level": "WARN", "event": "record-not-saved",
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

// While another check runs, a check does nothing.
func TestOtherCheck(t *testing.T) {
	t.Parallel()

	server, folder, services := hang(t)
	other := watchdogrecord.New(folder)

	err := other.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	log, err := check(t.Context(), server, folder, services)

	other.Unlock(t.Context())

	if err != nil || log != "" || services.restarts > 0 {
		t.Errorf("%v, %d restarts\n%s", err, services.restarts, log)
	}

	services.expect(t, server, folder, "silent", "restarted")
}

func TestMissingFolder(t *testing.T) {
	t.Parallel()

	server := serve(t, http.StatusOK, health(os.Getpid()))

	_, err := check(t.Context(), server, filepath.Join(t.TempDir(), "missing"), new(manager))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a check without its folder: %v", err)
	}
}
