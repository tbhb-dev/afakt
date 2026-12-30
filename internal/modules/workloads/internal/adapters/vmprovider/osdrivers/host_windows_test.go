// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
)

func TestCheckWorkloads(t *testing.T) {
	t.Parallel()

	if err := osdrivers.CheckWorkloads(); err == nil {
		t.Fatal("CheckWorkloads() = nil on windows; want error")
	}
}
