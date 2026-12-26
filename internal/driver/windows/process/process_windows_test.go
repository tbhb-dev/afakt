// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"errors"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/windows/process"
)

func TestSignatureCapabilityMatrix(t *testing.T) {
	t.Parallel()

	for _, requirement := range []string{"", "anchor apple"} {
		signed, err := process.System{}.Signed(t.Context(), os.Args[0], requirement)
		if signed || !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("requirement %q gave %t, %v; want unsupported", requirement, signed, err)
		}
	}

	if (process.System{}).Groups() {
		t.Error("Windows can't end a process group")
	}
}
