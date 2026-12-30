// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	_ "embed"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
)

const oneWord = "cat"

//go:embed testdata/commands.json
var commandCases []byte

// Safety: a broken list is an error, and a call that no entry permits is refused.
func TestAllows(t *testing.T) {
	t.Parallel()

	var cases []struct {
		List    string   `json:"list"`
		Call    []string `json:"call"`
		Allowed bool     `json:"allowed"`
		Broken  bool     `json:"broken"`
	}

	if json.Unmarshal(commandCases, &cases) != nil || len(cases) == 0 {
		t.Fatal("no cases")
	}

	script := func(text string, input bool) bool { return text == oneWord && !input }

	for _, item := range cases {
		// JSON can't hold a byte that isn't UTF-8, so BYTE stands for one.
		list, err := agents.ParseAllowedCommands(strings.ReplaceAll(item.List, "BYTE", "\xff"))
		allowed := domain.Allows(list, item.Call, false, script)

		if (err != nil) != item.Broken || allowed != item.Allowed {
			t.Errorf("%q with %.99s: want %v, got %v", item.Call, item.List, item.Allowed, err)
		}
	}
}

// A call through any number of wrappers keeps the restrictions on its arguments.
func TestWrappedOptions(t *testing.T) {
	t.Parallel()

	list, err := agents.ParseAllowedCommands(`[{"command":"git diff","refusedOptions":["-O"]}]`)
	if err != nil {
		t.Fatal(err)
	}

	rapid.Check(t, func(trial *rapid.T) {
		wrapper := rapid.SampledFrom([]string{"command", "env -i A=1", "xargs -n1"})
		prefix := rapid.SliceOfN(wrapper, 0, 10).Draw(trial, "wrappers")
		call := strings.Fields(strings.Join(prefix, " ") + " git -C repo diff")
		want := !slices.Contains(call, "xargs")

		if domain.Allows(list, call, false, nil) != want ||
			domain.Allows(list, append(call, "-O"), false, nil) {
			trial.Fatalf("wrong option check for %q", call)
		}
	})
}
