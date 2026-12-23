// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs //nolint:testpackage // These have no public names.

import (
	"errors"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const base = "base"

func TestCheckDisks(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]error{
		"work": nil, base: os.ErrInvalid, "a b": os.ErrInvalid, `..\x`: os.ErrInvalid,
	} {
		err := checkDisks([]workload.Disk{
			{Name: base, Path: "base.vhd", ReadOnly: true},
			{Name: name, Path: "work.VHD", ReadOnly: false},
		})
		if !errors.Is(err, want) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestCheckDisksSuffix(t *testing.T) {
	t.Parallel()

	err := checkDisks([]workload.Disk{{Name: base, Path: "base.raw", ReadOnly: true}})
	if err == nil || !errors.Is(err, os.ErrInvalid) || !strings.Contains(err.Error(), ".vhd") {
		t.Errorf("err = %v", err)
	}
}

// Destroy came before each of these reports, unless there is none.
func TestExit(t *testing.T) {
	t.Parallel()

	for report, want := range map[string]workload.VMExit{
		`{"Status":0,"ExitType":"GracefulExit"}`: {Status: 0, Reason: workload.VMStopped},
		`{"ExitType":"ForcedExit"}`:              {Status: 0, Reason: workload.VMDestroyed},
		"":                                       {Status: -1, Reason: workload.VMFailed},
	} {
		if got := exit(report, nil, report != ""); got != want {
			t.Errorf("exit(%q) = %+v", report, got)
		}
	}
}
