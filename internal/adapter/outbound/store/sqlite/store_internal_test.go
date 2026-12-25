// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

// SQLite's defaults can lose the last commit in a power failure.
func TestDurable(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "store.db")

	for path, want := range map[string][2]int{
		file:                       {3, 1}, // EXTRA, and on.
		file + "?_synchronous=off": {0, 1},
	} {
		database := storetest.OpenSQL(t, "sqlite", address(path))

		var got [2]int

		const query = "SELECT synchronous, fullfsync FROM pragma_synchronous, pragma_fullfsync"

		err := database.QueryRowContext(t.Context(), query).Scan(&got[0], &got[1])
		if err != nil || got != want {
			t.Errorf("%s: synchronous and fullfsync are %v, want %v: %v", path, got, want, err)
		}
	}
}
