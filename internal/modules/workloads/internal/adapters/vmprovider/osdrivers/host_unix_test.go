// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package osdrivers_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
)

func TestCheckWorkloads(t *testing.T) {
	t.Parallel()

	err := osdrivers.CheckWorkloads()
	if err != nil {
		t.Fatalf("CheckWorkloads() = %v; want nil", err)
	}
}
