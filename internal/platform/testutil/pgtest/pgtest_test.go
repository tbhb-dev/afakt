// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package pgtest_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
)

func TestOpen(t *testing.T) {
	t.Parallel()

	first, err := pgtest.Open(t).DeploymentID(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	second, err := pgtest.Open(t).DeploymentID(t.Context())
	if err != nil || first == second {
		t.Errorf("two tests share a database: %s and %s, %v", first, second, err)
	}
}
