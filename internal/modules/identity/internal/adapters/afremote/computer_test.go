// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afremote_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afremote"
)

func TestComputer(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"Lab.\n-Desk":           "lab.-desk",
		"!#_":                   "unknown",
		strings.Repeat("a", 70): strings.Repeat("a", 63),
	} {
		got := afremote.Computer(name)
		if got != want {
			t.Errorf("computer name = %q, want %q", got, want)
		}
	}
}
