// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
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
		{domain.MinFreeSpace, ""},
		{domain.MinFreeSpace - 1, "9.9"},
		{9_999_999_999, "9.3"},
		{0, "0.0"},
		{domain.MinFreeSpace + 1, ""},
	} {
		err := checkSpace(faultNames{}, row.free)
		if row.want == "" {
			if err != nil {
				t.Errorf("%d bytes: %v", row.free, err)
			}

			continue
		}

		want := "mac-disk-full: the disk for workloads has " + row.want + rest

		if !errors.Is(err, errDiskFull) || err == nil || err.Error() != want {
			t.Errorf("%d bytes: got %v, want %s", row.free, err, want)
		}
	}
}
