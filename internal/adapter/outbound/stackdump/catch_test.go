// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package stackdump_test

import (
	"bytes"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/stackdump"
	signals "go.tbhb.dev/afakt/internal/driver/signals/host"
)

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// lockedBuffer is a log that the test reads while the catcher writes it.
type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()

	n, _ := b.buffer.Write(p) // It never fails.

	return n, nil
}

func (b *lockedBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()

	return b.buffer.String()
}

const wrote = "event=stack-dump file.name=server-dump-"

// A server writes a dump each time that somebody asks for one, and goes on. If it doesn't
// catch the signal, this test's process ends, too. Only this test sends it.
func TestCatch(t *testing.T) {
	t.Parallel()

	self, err := os.FindProcess(os.Getpid())
	if err != nil || self.Signal(syscall.Signal(0)) != nil {
		t.Skip("this system has no such signals")
	}

	logs, folder := new(lockedBuffer), t.TempDir()
	stop := stackdump.Catch(
		t.Context(), slog.New(slog.NewTextHandler(logs, nil)), folder, signals.New().Quit,
	)

	for round := 1; round <= 2; round++ {
		dump := awaitDump(t, self, folder, logs, round)
		if !strings.Contains(dump, ".TestCatch") {
			t.Errorf("no stack of the program in the dump: %.2000s", dump)
		}
	}

	stop()

	if strings.Count(logs.String(), wrote) != 2 {
		t.Errorf("the log: %s", logs)
	}

	checkNoFile(t, self, filepath.Join(folder, "missing", "folder"))
}

// awaitDump asks this process for a dump, waits until the log says that it's the nth, and
// returns it. A file's time can't say that, because the system's clock for files is coarse.
// It empties the file, so the next dump can't be this one.
func awaitDump(
	t *testing.T, self *os.Process, folder string, logs *lockedBuffer, nth int,
) string {
	t.Helper()

	start := time.Now()

	requireOK(t, self.Signal(syscall.SIGQUIT))

	for strings.Count(logs.String(), wrote) < nth {
		if time.Since(start) > time.Minute {
			t.Fatalf("no dump %d: %s", nth, logs)
		}

		<-time.After(10 * time.Millisecond)
	}

	name := filepath.Join(folder, stackdump.Folder(folder).Newest(time.Time{}))

	dump, err := os.ReadFile(name) // #nosec G304 -- The test's own.
	requireOK(t, err)
	requireOK(t, os.Truncate(name, 0))

	return string(dump)
}

// checkNoFile expects a server that can't have a file to catch the signal, too.
func checkNoFile(t *testing.T, self *os.Process, folder string) {
	t.Helper()

	var logs bytes.Buffer

	end := stackdump.Catch(
		t.Context(), slog.New(slog.NewTextHandler(&logs, nil)), folder, signals.New().Quit,
	)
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

// Without a folder, the server has no place for dumps, so it leaves SIGQUIT alone.
func TestCatchWithoutFolder(t *testing.T) {
	t.Parallel()

	asked := false
	quit := func() (<-chan os.Signal, func()) {
		asked = true

		return nil, func() {}
	}

	stackdump.Catch(t.Context(), slog.New(slog.DiscardHandler), "", quit)()

	if asked {
		t.Error("the catcher took the signal without a folder")
	}
}
