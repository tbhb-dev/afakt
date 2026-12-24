// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

func TestTryNeedsDatabase(t *testing.T) {
	t.Parallel()

	for store, postgres := range map[string]string{"": "", t.TempDir(): "postgres://db"} {
		cfg := listenerConfig("127.0.0.1", "")
		cfg.Folders.Store, cfg.PostgresURL = store, postgres

		err := Try(t.Context(), slog.New(slog.DiscardHandler), cfg)
		if !errors.Is(err, errTryStore) {
			t.Errorf("store %q, PostgreSQL %q: %v", store, postgres, err)
		}
	}
}

func TestAwaitReady(t *testing.T) {
	t.Parallel()

	failed := io.ErrClosedPipe // Any error of a server.

	for name, test := range map[string]struct {
		answer  time.Duration // When the server is ready.
		refusal error         // What it says before that.
		end     time.Duration // When it ends by itself.
		failure error         // With this error.
		cancel  time.Duration // When the caller gives up.
		want    error
		took    time.Duration
	}{
		"ready": {
			2 * time.Second, failed, time.Hour, nil, time.Hour, nil, 2 * time.Second,
		},
		"broken": {
			time.Hour, failed, time.Second, failed, time.Hour, failed, time.Second,
		},
		"ended": {
			time.Hour, failed, time.Second, nil, time.Hour, errTryEnded, time.Second,
		},
		"interrupted": {
			time.Hour, failed, time.Hour, nil, time.Second, context.Canceled, time.Second,
		},
		"slow": {
			time.Hour, failed, time.Hour, nil, time.Hour, errTryLimit, tryLimit,
		},
		"unsupported": {
			time.Hour, errors.ErrUnsupported, time.Hour, nil, time.Hour,
			errors.ErrUnsupported, tryInterval,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				start := time.Now()

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				// Half an interval keeps each event apart from the questions.
				defer time.AfterFunc(test.cancel-tryInterval/2, cancel).Stop()

				server, stop := context.WithCancel(ctx)
				defer stop()

				ended := endAfter(server, test.end-tryInterval/2, test.failure)
				err := awaitReady(ctx, stop, ended, func(context.Context) error {
					if time.Since(start) < test.answer {
						return test.refusal
					}

					return nil
				})

				took := time.Since(start).Round(tryInterval)
				if !errors.Is(err, test.want) || took != test.took {
					t.Errorf("got %v after %s, want %v after %s", err, took, test.want, test.took)
				}
			})
		})
	}
}

// endAfter stands for a server that ends with ctx, or by itself with a failure.
func endAfter(ctx context.Context, after time.Duration, failure error) <-chan error {
	ended := make(chan error, 1)

	go func() {
		select {
		case <-ctx.Done():
			ended <- nil
		case <-time.After(after):
			ended <- failure
		}
	}()

	return ended
}

// earlierDatabase makes a database that lacks the newest migration, and returns the
// number of the one before that.
func earlierDatabase(t *testing.T, path string) (*sql.DB, int) {
	t.Helper()

	files, err := filepath.Glob("../../adapter/outbound/store/sqlite/migrations/*.up.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations: %v", err)

		return nil, 0
	}

	version := len(files) - 1
	statements := make([]string, 0, len(files)+1)

	for _, file := range files[:version] {
		text, err := os.ReadFile(file) // #nosec G304 -- A migration of this repository.
		requireOK(t, err)

		statements = append(statements, string(text))
	}

	database := storetest.OpenSQL(t, "sqlite", path)
	for _, statement := range append(statements,
		"CREATE TABLE schema_migrations (version uint64, dirty bool)",
		fmt.Sprintf("INSERT INTO schema_migrations VALUES (%d, false)", version),
	) {
		_, err := database.ExecContext(t.Context(), statement)
		requireOK(t, err)
	}

	return database, version
}
