// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // The check is private to the launch.

import (
	"errors"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
)

func TestCheckSpace(t *testing.T) {
	t.Parallel()

	const folder = "/workloads"

	check := func(free uint64, err error) error {
		return checkSpace(folder, func(asked string) (uint64, error) {
			if asked != folder {
				t.Errorf("asked for the disk of %q", asked)
			}

			return free, err
		})
	}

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
		err := check(row.free, nil)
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

	// Without a number, the disk isn't known to have space, or to be full.
	err := check(workload.MinFreeSpace, os.ErrPermission)
	if _, named := faults.Of(err); !errors.Is(err, os.ErrPermission) || named {
		t.Errorf("unreadable space: %v", err)
	}
}
