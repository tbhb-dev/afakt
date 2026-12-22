// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload //nolint:testpackage // Match the sentinel error.

import (
	"errors"
	"testing"
)

// A mistyped or unsupported command must not fall through to supervising.
func TestRunRefusesUnknownCommand(t *testing.T) {
	t.Parallel()

	err := Run(t.Context(), []string{"no-such-command"})
	if !errors.Is(err, errCommand) {
		t.Fatalf("Run = %v; want %v", err, errCommand)
	}
}
