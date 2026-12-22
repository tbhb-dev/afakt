// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Test the private workload matching predicate.

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestMatches(t *testing.T) {
	t.Parallel()

	var spec workload.WorkloadSpec

	spec.Labels = map[string]string{workloadLabel: "example"}
	if !matches(spec, "example") {
		t.Fatal("local workload did not match")
	}

	if matches(spec, "missing") {
		t.Fatal("unrelated workload matched")
	}

	spec.Owner = workload.Owner{WorkloadID: "example", Generation: 1}
	if matches(spec, "example") {
		t.Fatal("managed workload matched")
	}
}

func TestMissingAssets(t *testing.T) {
	t.Setenv("AFAKT_VM_ASSETS", "")

	_, err := (Workloads{}).Create(t.Context())
	if err == nil || !strings.Contains(err.Error(), "AFAKT_VM_ASSETS must be set") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUnknownWorkload(t *testing.T) {
	t.Setenv("AFAKT_VM_ASSETS", t.TempDir())

	err := (Workloads{}).Delete(t.Context(), "missing")
	if err == nil || !strings.Contains(err.Error(), `no such local workload "missing"`) {
		t.Fatalf("unexpected error: %v", err)
	}
}
