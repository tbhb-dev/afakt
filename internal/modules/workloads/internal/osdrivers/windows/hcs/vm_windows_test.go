// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs //nolint:testpackage // These have no public names.

import (
	"errors"
	"os"
	"testing"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
)

const base = "base"

func TestCheckDisks(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]error{
		"work": nil, base: os.ErrInvalid, "a b": os.ErrInvalid, `..\x`: os.ErrInvalid,
	} {
		err := checkDisks([]workloads.Disk{
			{Name: base, Path: "", ReadOnly: true}, {Name: name, Path: "", ReadOnly: false},
		})
		if !errors.Is(err, want) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// Destroy came before each of these reports, unless there is none.
func TestExit(t *testing.T) {
	t.Parallel()

	for report, want := range map[string]workloads.VMExit{
		`{"Status":0,"ExitType":"GracefulExit"}`: {Status: 0, Reason: workloads.VMStopped},
		`{"ExitType":"ForcedExit"}`:              {Status: 0, Reason: workloads.VMDestroyed},
		"":                                       {Status: -1, Reason: workloads.VMFailed},
	} {
		if got := exit(report, nil, report != ""); got != want {
			t.Errorf("exit(%q) = %+v", report, got)
		}
	}
}
