// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/agents"
)

// Safety: a broken list of allowed commands is an error, and never an empty list.
func TestParseAllowedCommandsRefuses(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"[{\"command\":\"a\xff\"}]",
		`[{"command":"cat","more":1}]`,
		`null`,
		`[{"command":"cat"},{"command":"cat"}]`,
	} {
		list, err := agents.ParseAllowedCommands(text)
		if err == nil || list != nil {
			t.Errorf("%q: %v, %v", text, list, err)
		}
	}
}
