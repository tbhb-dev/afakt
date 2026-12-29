// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shellguard_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "embed"

	"go.tbhb.dev/afakt/internal/adapter/outbound/shellguard"
)

//go:embed testdata/commands.json
var list string

func TestCommands(t *testing.T) {
	t.Parallel()

	// The first file has the examples of the design, each with its own list.
	for file, count := range map[string]int{"examples.json": 40, "cases.json": 51, "nested.json": 80, "lists.json": 19} {
		var cases []struct {
			Command string `json:"command"`
			List    string `json:"list"`
			Allowed bool   `json:"allowed"`
			Broken  bool   `json:"broken"`
		}

		data, err := os.ReadFile(filepath.Clean("testdata/" + file))
		if err != nil || json.Unmarshal(data, &cases) != nil || len(cases) != count {
			t.Fatalf("%s has %d cases, %v", file, len(cases), err)
		}

		for _, item := range cases {
			if item.List == "" {
				item.List = list
			}

			refused, err := shellguard.Refused(item.List, item.Command)
			if (err != nil) != item.Broken || (refused == "" && err == nil) != item.Allowed {
				t.Errorf("%q: unexpected refusal %q, %v", item.Command, refused, err)
			}
		}
	}
}

func FuzzCommands(f *testing.F) {
	f.Fuzz(func(t *testing.T, text string) {
		refused, err := shellguard.Refused(`[{"command":"cat"}]`, "make; "+text)
		if err != nil || refused == "" {
			t.Fatal("allowed make", err)
		}
	})
}
