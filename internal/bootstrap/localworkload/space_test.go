// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // The check is private to the launch.

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
)

func TestCheckSpace(t *testing.T) {
	t.Parallel()

	const rest = " GiB free, and starting one needs 10 GiB. Free some space first. " +
		"To see your workloads, run afakt workload list --local"

	// The last row has space again after the refusals.
	for _, row := range []struct {
		free uint64
		want string
	}{
		{workload.MinFreeSpace, ""},
		{workload.MinFreeSpace - 1, "9.9"},
		{9_999_999_999, "9.3"},
		{0, "0.0"},
		{workload.MinFreeSpace + 1, ""},
	} {
		err := checkSpace(row.free)
		if row.want == "" {
			if err != nil {
				t.Errorf("%d bytes: %v", row.free, err)
			}

			continue
		}

		fault, _ := faults.Of(err)
		want := "mac-disk-full: the disk for workloads has " + row.want + rest

		if fault != faults.MacDiskFull || err == nil || err.Error() != want {
			t.Errorf("%d bytes: got the fault %q and %v, want %s", row.free, fault, err, want)
		}
	}
}
