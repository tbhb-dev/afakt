// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/stackdump"
)

// A server writes a dump each time that somebody asks for one, and goes on. If it doesn't
// catch the signal, this test's process ends, too. Only this test sends it.
func TestStackDump(t *testing.T) {
	t.Parallel()

	self, err := os.FindProcess(os.Getpid())
	if err != nil || self.Signal(syscall.Signal(0)) != nil {
		t.Skip("this system has no such signals")
	}

	var logs bytes.Buffer

	state := stateFolder(t)
	send, stop := startSignIns(t, &logs, state, secretstoretest.NewFake(0), nil, llmupstream.Options{})

	for range 2 {
		dump := awaitDump(t, self, state)

		status, answer := send("GET /api/v1/secrets", "")
		if status != http.StatusOK || !strings.Contains(dump, "bootstrap/server.serveAll ") {
			t.Errorf("%d %s, after the dump %.2000s", status, answer, dump)
		}
	}

	requireOK(t, stop())

	if strings.Count(logs.String(), "event=stack-dump file.name=server-dump-") != 2 {
		t.Errorf("the log: %s", &logs)
	}

	checkNoFile(t, self, filepath.Join(state, "server.db"))
}

// awaitDump asks this process for a dump, and returns it.
func awaitDump(t *testing.T, self *os.Process, state string) string {
	t.Helper()

	start, name := time.Now(), ""

	requireOK(t, self.Signal(syscall.SIGQUIT))

	for name == "" && time.Since(start) < time.Minute {
		<-time.After(10 * time.Millisecond) // Only the file says that it's there.

		name = stackdump.Folder(state).Newest(t.Context(), start)
	}

	dump, err := os.ReadFile(filepath.Join(state, name)) // #nosec G304 -- The test's own.
	requireOK(t, err)

	return string(dump)
}

// checkNoFile expects a server that can't have a file to catch the signal, too.
func checkNoFile(t *testing.T, self *os.Process, folder string) {
	t.Helper()

	var logs bytes.Buffer

	end := catchDumps(t.Context(), slog.New(slog.NewTextHandler(&logs, nil)), folder)
	caught := make(chan os.Signal, 1)

	signal.Notify(caught, syscall.SIGQUIT)
	defer signal.Stop(caught)

	requireOK(t, self.Signal(syscall.SIGQUIT))
	<-caught
	end()

	// Without a file, the dump fails for the same reason, and before it collects a stack.
	_, reason, _ := strings.Cut(logs.String(), "error=")
	reason, _, _ = strings.Cut(reason, "\n")

	if strings.Count(logs.String(), reason) != 2 {
		t.Errorf("the reasons differ: %s", &logs)
	}

	for text, want := range map[string]bool{
		"the server can't write stack dumps": true, "event=stack-dump-failed": true, folder: false,
	} {
		if strings.Contains(logs.String(), text) != want {
			t.Errorf("without a file, %q in the log has to be %t: %s", text, want, &logs)
		}
	}
}
