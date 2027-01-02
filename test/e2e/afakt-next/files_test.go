// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktnext_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

func TestServerMissesFiles(t *testing.T) {
	t.Parallel()

	binary := testutil.Binary(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BINARY"))
	folder := workloadstest.Folder(t)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	port := takePort(t)
	address := port.Addr().String()
	requireFileOK(t, port.Close())

	log, err := os.CreateTemp(t.TempDir(), "server-log")
	requireFileOK(t, err)
	t.Cleanup(func() { _ = log.Close() })
	cmd := serverCommand(ctx, binary, folder, address)
	cmd.Env = append(cmd.Env, "USERPROFILE="+folder)

	cmd.Stderr = log
	requireFileOK(t, cmd.Start())
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("server log:\n%s", readFileTestLog(t, log))
		}
	})

	expectDatabase(t, ctx, address, true, time.Minute)

	files := []string{"server.db.lock"}
	// Windows allows the lock to move, but holds the database open without delete sharing.
	if os.Getenv("AFAKT_TEST_SQLITE_LOCK_ONLY") == "" {
		files = append(files, "server.db")
	}

	for _, name := range files {
		path := filepath.Join(folder, name)
		requireFileOK(t, os.Rename(path, path+".away"))
		awaitFileFault(t, ctx, log, name)
		expectDatabase(t, ctx, address, false, 5*time.Second)

		requireFileOK(t, os.WriteFile(path, nil, 0o600))
		// Let the last readiness answer expire before probing the replacement.
		time.Sleep(time.Second)
		expectDatabase(t, ctx, address, false, 5*time.Second)

		requireFileOK(t, os.Remove(path))
		requireFileOK(t, os.Rename(path+".away", path))
		expectDatabase(t, ctx, address, true, 5*time.Second)
	}
}

func awaitFileFault(t *testing.T, ctx context.Context, log *os.File, name string) {
	t.Helper()

	wait, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	const advice = "someone deleted or replaced this file, so stop the server and start it again"
	for wait.Err() == nil {
		for line := range strings.SplitSeq(readFileTestLog(t, log), "\n") {
			if strings.Contains(line, `"fault":"server-folder-deleted"`) &&
				strings.Contains(line, `"subject":"`+name+`"`) &&
				strings.Contains(line, `"state":"unresolved"`) && strings.Contains(line, advice) {
				return
			}
		}

		<-time.After(20 * time.Millisecond)
	}

	t.Fatalf("no idle fault report for %s within 15 seconds", name)
}

func expectDatabase(t *testing.T, ctx context.Context, address string, ready bool, limit time.Duration) {
	t.Helper()

	wait, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	var body string
	var err error
	for wait.Err() == nil {
		body, err = testutil.Get(wait, address, "/readyz")
		if ready && err == nil && strings.Contains(body, `"database":true`) ||
			!ready && err != nil && strings.Contains(err.Error(), "503 Service Unavailable") &&
				strings.Contains(body, `"database":false`) {
			return
		}

		<-time.After(20 * time.Millisecond)
	}

	t.Fatalf("want database ready = %t, got %q, %v", ready, body, err)
}

func readFileTestLog(t *testing.T, log *os.File) string {
	t.Helper()

	const logLimit = 1 << 20

	data, err := io.ReadAll(io.NewSectionReader(log, 0, logLimit))
	requireFileOK(t, err)

	return string(data)
}

func requireFileOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
