// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

func TestCheckCommand(t *testing.T) {
	t.Parallel()

	// JSON would alter the first, and the second doesn't fit in a guest request.
	for _, arg := range []string{"\xff", strings.Repeat("a", 32<<10)} {
		err := domain.CheckCommand([]string{"echo", arg})
		if err == nil {
			t.Fatal("a command that the guest can't get as written has no error")

			return
		}

		// The text is the one that afakt has always printed.
		if !errors.Is(err, fs.ErrInvalid) ||
			err.Error() != "the command must be UTF-8 and at most 32 KiB: invalid argument" {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	err := domain.CheckCommand([]string{"echo", "\u00e9\n"})
	if err != nil {
		t.Fatalf("a usable command: %v", err)
	}
}
