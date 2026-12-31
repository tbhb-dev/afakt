// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver_test

import (
	"database/sql"
	"log/slog"
	"path/filepath"
	"testing"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/platform/temporalserver"
)

// The start of a workflow doesn't read the namespace from the history's database. Such a
// read waits behind every write there, and Temporal says "namespace not found" when it
// waits too long, so a server on a slow disk failed to start.
func TestStartKnowsItsNamespace(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	log := slog.New(slog.DiscardHandler)

	server, err := temporalserver.Start(t.Context(), buildName, folder, log)
	if err != nil || server == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	t.Cleanup(func() {
		err := server.Stop()
		if err != nil {
			t.Error(err)
		}
	})

	history, err := sql.Open("sqlite",
		"file:"+filepath.Join(folder, "builtin-temporal.db")+"?_pragma=busy_timeout(5000)")
	if err != nil || history == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	defer func() { _ = history.Close() }()

	rename := func(from, to string) {
		_, err := history.ExecContext(t.Context(),
			"UPDATE namespaces SET name = $1 WHERE name = $2", to, from)
		if err != nil {
			t.Fatal(err)
		}
	}

	var options client.StartWorkflowOptions

	options.TaskQueue = "nobody"

	// Temporal reads its namespaces again from time to time. A start that falls
	// together with that fails, so try a few times.
	for _, id := range []string{"first", "second", "third"} {
		name := server.GetDefaultNamespace()
		rename(name, "renamed")

		options.ID = id
		_, err = server.Client.ExecuteWorkflow(t.Context(), options, "job")

		rename("renamed", name)

		if err == nil {
			return
		}
	}

	t.Error(err)
}
