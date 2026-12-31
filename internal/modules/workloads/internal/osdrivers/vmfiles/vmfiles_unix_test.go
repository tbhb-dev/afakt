// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package vmfiles_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/vmfiles"
)

// Linux and macOS share what no VM writes to.
func TestHost(t *testing.T) {
	t.Parallel()

	if shape := vmfiles.Host(); shape != vmfiles.Raw {
		t.Fatalf("Host() = %q; want raw files", shape)
	}
}
