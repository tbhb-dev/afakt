// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/app/workload"
)

func TestCheckCommand(t *testing.T) {
	t.Parallel()

	// JSON would alter the first, and the second doesn't fit in a guest request.
	for _, arg := range []string{"\xff", strings.Repeat("a", 32<<10)} {
		err := workload.CheckCommand([]string{"echo", arg})
		if err == nil {
			t.Fatal("a command that the guest can't get as written has no error")

			return
		}

		if !errors.Is(err, os.ErrInvalid) || strings.Contains(err.Error(), arg) {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	err := workload.CheckCommand([]string{"echo", "\u00e9\n"})
	if err != nil {
		t.Fatalf("a usable command: %v", err)
	}
}
