// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs //nolint:testpackage // These have no public names.

import (
	"errors"
	"os"
	"testing"

	"github.com/Microsoft/go-winio/pkg/guid"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const base = "base"

func TestCheckDisks(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]error{
		"work": nil, base: os.ErrInvalid, "a b": os.ErrInvalid, `..\x`: os.ErrInvalid,
	} {
		err := checkDisks([]workload.Disk{
			{Name: base, Path: "", ReadOnly: true}, {Name: name, Path: "", ReadOnly: false},
		})
		if !errors.Is(err, want) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestAccount(t *testing.T) {
	t.Parallel()

	id, err := guid.FromString("00000001-0002-0003-0400-000005000000")
	if got := account(id); err != nil || got != "S-1-5-83-1-1-196610-4-5" {
		t.Errorf("account = %s, %v", got, err)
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
