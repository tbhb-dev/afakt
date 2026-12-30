// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"strings"
	"testing"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
)

// The owner keeps 8 GiB of memory and no processor, unless something says otherwise.
func TestDefaultConfig(t *testing.T) {
	t.Parallel()

	config := workloads.DefaultConfig()
	want := workloads.Config{ReservedMemory: "8GiB", ReservedCPUs: 0, ReservedBytes: 8 << 30}

	if config != want {
		t.Errorf("got %+v", config)
	}

	err := config.Validate()
	if err != nil || config != want {
		t.Errorf("after the check: %+v, %v", config, err)
	}
}

// A reserve within the bounds is accepted, and its bytes are counted.
func TestConfigValidate(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		memory string
		cpus   int
		bytes  int64
	}{
		{"8GiB", 2, 8 << 30},
		{"0B", 65535, 0},
		{"512MiB", 0, 512 << 20},
	} {
		config := workloads.DefaultConfig()
		config.ReservedMemory, config.ReservedCPUs = test.memory, test.cpus

		err := config.Validate()
		if err != nil || config.ReservedBytes != test.bytes {
			t.Errorf("%s and %d: %+v, %v", test.memory, test.cpus, config, err)
		}
	}
}

// Safety: a reserve that can't be one is refused with the name of its key, and
// no count of bytes changes.
func TestConfigValidateRefuses(t *testing.T) {
	t.Parallel()

	const size, count = "workloads.reserved_memory", "workloads.reserved_cpus"

	for _, test := range []struct {
		memory string
		cpus   int
		key    string
	}{
		{"-1GiB", 0, size},
		{"8GB", 0, size},
		{"8", 0, size},
		{"", 0, size},
		{"9999999999TiB", 0, size},
		{"1GiB", -1, count},
		{"1GiB", 65536, count},
	} {
		config := workloads.DefaultConfig()
		config.ReservedMemory, config.ReservedCPUs = test.memory, test.cpus

		err := config.Validate()
		if err == nil || !strings.Contains(err.Error(), test.key) || config.ReservedBytes != 8<<30 {
			t.Errorf("%q and %d: %+v, %v", test.memory, test.cpus, config, err)
		}
	}
}
