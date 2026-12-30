// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlitetest_test

import (
	"testing"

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
