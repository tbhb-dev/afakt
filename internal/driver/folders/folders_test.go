// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

func TestLimitSocket(t *testing.T) {
	t.Parallel()

	// The limit counts bytes, and this letter has two.
	longest := strings.Repeat("s", 101) + "é"

	err := folders.LimitSocket(longest, 103)
	if err != nil {
		t.Fatalf("103 bytes: %v", err)
	}

	over := longest + "s"

	err = folders.LimitSocket(over, 103)
	if err == nil || !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("104 bytes: got %v, want os.ErrInvalid", err)

		return
	}

	for _, want := range []string{over, "104 bytes", "103-byte limit"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("104 bytes error %q missing %q", err, want)
		}
	}
}
