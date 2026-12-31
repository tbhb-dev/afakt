// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/windows/hcs"
)

// The computer that runs this may lack Hyper-V, and then the error says so.
func TestCheckWorkloads(t *testing.T) {
	t.Parallel()

	err := osdrivers.CheckWorkloads()
	if err != nil && !errors.Is(err, hcs.ErrUnavailable) {
		t.Fatalf("CheckWorkloads() = %v; want nil or %v", err, hcs.ErrUnavailable)
	}
}
