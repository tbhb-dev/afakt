// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents_test

import (
	"reflect"
	"strings"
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
		`[{"command":"cat","refusedOptions":["n"]}]`,
		`[{"command":"` + strings.Repeat("a", 8<<10) + `"}]`,
	} {
		list, err := agents.ParseAllowedCommands(text)
		if err == nil || list != nil {
			t.Errorf("%q: %v, %v", text, list, err)
		}
	}
}

// Safety: a list keeps the options that each of its commands refuses.
func TestParseAllowedCommandsKeepsRefusedOptions(t *testing.T) {
	t.Parallel()

	list, err := agents.ParseAllowedCommands(`[{"command":"git diff","refusedOptions":["-O"]}]`)

	want := []agents.AllowedCommand{{Command: "git diff", RefusedOptions: []string{"-O"}}}
	if err != nil || !reflect.DeepEqual(list, want) {
		t.Errorf("%v, %v, want %v", list, err, want)
	}
}
