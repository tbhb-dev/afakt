// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"bufio"
	"context"
	"io"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
)

// writerEnv names the database that a child process creates a project in.
const writerEnv, committed = "AFAKT_TEST_PROJECT_WRITER", "committed\n"

// OpenAt opens the database at an address as the server does in production, with the
// migrations of the module and of the outbox and the history.
type OpenAt func(ctx context.Context, address string) (*database.DB, error)

// opened is a server on the database at address, which the test's end closes.
func opened(t *testing.T, open OpenAt, address string) server {
	t.Helper()

	pool, err := open(t.Context(), address)
	if err != nil {
		t.Fatal(err)

		return server{store: nil, handle: nil} // For the nil analyzer.
	}

	t.Cleanup(func() { must(t, pool.Close()) })

	return newServer(pool)
}

// Hold is the whole of a test named TestProjectWriter, which [Survives] runs in a child
// process. In a normal run it does nothing.
func Hold(t *testing.T, open OpenAt) {
	t.Helper()

	address := os.Getenv(writerEnv)
	if address == "" {
		return
	}

	_, err := opened(t, open, address).store.CreateProject(t.Context(), "survivor", operator())
	must(t, err)

	_, err = os.Stdout.WriteString(committed)
	must(t, err)

	// The parent kills this process. Its own end closes the input.
	_, _ = io.Copy(io.Discard, os.Stdin)
}

// Survives ends a process right after the store confirms a new project, and expects the
// project, its history, and its event.
func Survives(t *testing.T, open OpenAt, address string) {
	t.Helper()

	child := databasetest.Child(t, "TestProjectWriter", writerEnv+"="+address)

	_, err := child.StdinPipe()
	must(t, err)

	output, err := child.StdoutPipe()
	must(t, err)
	must(t, child.Start())

	line, err := bufio.NewReader(output).ReadString('\n')
	if line != committed {
		t.Fatalf("the child said %q: %v", line, err)
	}

	must(t, child.Process.Kill())
	_ = child.Wait() // It reports the kill.

	after := opened(t, open, address)
	env := world{first: after, second: after, postgres: false}
	env.wantRows(t, "1 1 1")

	if got := env.read(t, "survivor"); got.Revision != 1 {
		t.Errorf("the survivor: %+v", got)
	}

	env.wantHistory(t)
}
