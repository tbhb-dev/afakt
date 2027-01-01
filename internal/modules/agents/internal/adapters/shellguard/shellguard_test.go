// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shellguard_test

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/adapters/shellguard"
)

// The present parser's cases. They move here when that parser goes.
const cases = "../../../../../adapter/outbound/shellguard/testdata/"

// Safety: a text with a call that the list doesn't allow is refused.
func TestCommands(t *testing.T) {
	t.Parallel()

	// Without this list, every case below fails.
	list, _ := os.ReadFile(cases + "commands.json")

	// The first file has the examples of the design, each with its own list.
	for file, count := range map[string]int{
		"examples.json": 40, "cases.json": 51, "nested.json": 80, "wrappers.json": 56,
	} {
		var all []struct {
			Command string `json:"command"`
			List    string `json:"list"`
			Allowed bool   `json:"allowed"`
		}

		data, err := os.ReadFile(filepath.Clean(cases + file))
		if err != nil || json.Unmarshal(data, &all) != nil || len(all) != count {
			t.Fatalf("%s has %d cases, %v", file, len(all), err)
		}

		for _, item := range all {
			refused, err := shellguard.Refused(cmp.Or(item.List, string(list)), item.Command)
			if err != nil || (refused == "") != item.Allowed {
				t.Errorf("%q: unexpected refusal %q, %v", item.Command, refused, err)
			}
		}
	}
}

// Safety: no text gets a program that the list lacks past the check.
func FuzzCommands(f *testing.F) {
	f.Fuzz(func(t *testing.T, text string) {
		inner := "make; " + text
		wrapped := "env xargs bash -c '" + strings.ReplaceAll(inner, "'", "'\\''") + "'"

		for _, source := range []string{inner, wrapped} {
			refused, err := shellguard.Refused(`[{"command":"cat"}]`, source)
			if err != nil || refused == "" {
				t.Fatal("allowed make", err)
			}
		}
	})
}
