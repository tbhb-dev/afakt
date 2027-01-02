// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlitetest_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

func TestOpen(t *testing.T) {
	t.Parallel()

	first, err := sqlitetest.Open(t).DeploymentID(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	second, err := sqlitetest.Open(t).DeploymentID(t.Context())
	if err != nil || first == second {
		t.Errorf("two tests share a database: %s and %s, %v", first, second, err)
	}
}

// The settings of a path have to win over the server's own, which come after them.
func TestFastPath(t *testing.T) {
	t.Parallel()

	opened, err := sqlite.Open(t.Context(), sqlitetest.FastPath(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = opened.Close() })

	statements, err := opened.For("sqlitetest").Querier(t.Context())
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	const query = "SELECT synchronous, journal_mode FROM pragma_synchronous, pragma_journal_mode"

	var (
		synchronous int
		journal     string
	)

	err = statements.QueryRowContext(t.Context(), query).Scan(&synchronous, &journal)
	if err != nil || synchronous != 0 || journal != "memory" {
		t.Errorf("synchronous is %d and the journal is in %q: %v", synchronous, journal, err)
	}
}
