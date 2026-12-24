// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

func TestAwaitReady(t *testing.T) {
	t.Parallel()

	const never = 3600

	unsupported := errors.ErrUnsupported

	for name, test := range map[string]struct {
		ready, end, cancel int // The second when the server or the caller does it.
		failure, want      error
		took               int
	}{
		"ready":       {2, never, never, nil, nil, 2},
		"broken":      {never, 1, never, io.ErrClosedPipe, io.ErrClosedPipe, 1},
		"ended":       {never, 1, never, nil, errTryEnded, 1},
		"interrupted": {never, never, 1, nil, context.DeadlineExceeded, 1},
		"slow":        {never, never, never, nil, errTryLimit, 60},
		"unsupported": {never, never, never, unsupported, unsupported, 0},
	} {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()

			ctx, cancel := context.WithTimeout(t.Context(), time.Duration(test.cancel)*time.Second)
			defer cancel()

			server, stop := context.WithCancel(ctx)
			defer stop()

			ended := make(chan error, 1)

			go func() {
				select {
				case <-server.Done():
					ended <- nil
				case <-time.After(time.Duration(test.end) * time.Second):
					ended <- test.failure
				}
			}()

			err := awaitReady(ctx, stop, ended, func(context.Context) error {
				if time.Since(start) >= time.Duration(test.ready)*time.Second {
					return nil
				}

				return cmp.Or(test.failure, io.EOF)
			})

			took := int(time.Since(start).Seconds())
			if !errors.Is(err, test.want) || took != test.took {
				t.Errorf("%s: %v after %d s, want %v after %d s", name, err, took, test.want, test.took)
			}
		})
	}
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

	var script strings.Builder

	for _, file := range files[:version] {
		script.Write(readFile(t, file))
	}

	fmt.Fprintf(&script, `CREATE TABLE schema_migrations (version uint64, dirty bool);
		INSERT INTO schema_migrations VALUES (%d, false)`, version)

	database := storetest.OpenSQL(t, "sqlite", path)
	_, err = database.ExecContext(t.Context(), script.String())
	requireOK(t, err)

	return database, version
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(path) // #nosec G304 -- The test names the file.
	requireOK(t, err)

	return data
}
