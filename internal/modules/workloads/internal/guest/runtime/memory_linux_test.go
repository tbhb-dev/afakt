// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // The limit has no public name.

import (
	"testing"

	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"
)

func TestMemoryLimit(t *testing.T) {
	t.Parallel()

	const mebibyte = 1 << 20

	for _, test := range []struct{ total, want uint64 }{
		{5943 * mebibyte, 5559 * mebibyte}, // what the kernel has of 6 GiB
		{769 * mebibyte, 385 * mebibyte},
		{768 * mebibyte, 384 * mebibyte},
		{128 * mebibyte, 64 * mebibyte},
		{1, 1},
	} {
		got := memoryLimit(test.total)
		if got != test.want {
			t.Errorf("limit of %d = %d, want %d", test.total, got, test.want)
		}
	}
}

// The limit is that of this machine's memory. The kernel ends one program at a
// time, because nothing in the spec asks for more.
func TestLimitMemory(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // The limit reads nothing else.
	spec := oci.Spec{Linux: &specs.Linux{}}

	err := limitMemory(t.Context(), nil, nil, &spec)
	if err != nil {
		t.Fatal(err)
	}

	resources := spec.Linux.Resources
	if resources == nil || resources.Memory == nil || resources.Memory.Limit == nil ||
		*resources.Memory.Limit <= 0 || len(resources.Unified) != 0 {
		t.Errorf("resources: %+v", resources)
	}
}
