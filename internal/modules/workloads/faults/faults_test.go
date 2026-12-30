// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import (
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/faults"
)

// A fault's name leads a person to its page, so each name stays the page's.
func TestAll(t *testing.T) {
	t.Parallel()

	all := faults.All()
	names := make([]string, 0, len(all))

	for _, fault := range all {
		names = append(names, fault.String())
	}

	want := []string{
		"cached-image-damaged",
		"image-download-slow",
		"image-registry-unreachable",
		"worker-identity-unavailable",
	}
	if !slices.Equal(names, want) {
		t.Errorf("faults %q, want %q", names, want)
	}
}
