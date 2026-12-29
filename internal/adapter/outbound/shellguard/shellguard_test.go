// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shellguard_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/shellguard"
)

const list = "testdata/commands.json"

func TestCommands(t *testing.T) {
	t.Parallel()

	for file, count := range map[string]int{"cases.json": 51, "nested.json": 49} {
		var cases []struct {
			Command string `json:"command"`
			Allowed bool   `json:"allowed"`
			Needs   string `json:"needs"`
		}

		data, err := os.ReadFile(filepath.Clean("testdata/" + file))
		if err != nil || json.Unmarshal(data, &cases) != nil || len(cases) != count {
			t.Fatal("read command cases", err)
		}

		for _, item := range cases {
			reason := shellguard.Refusal(list, item.Command)
			if (reason == "") != (item.Allowed && item.Needs == "") {
				t.Errorf("%q: unexpected decision %q", item.Command, reason)
			}
		}
	}
}

func FuzzCommands(f *testing.F) {
	f.Fuzz(func(t *testing.T, text, rules string) {
		path := filepath.Join(t.TempDir(), "list")

		err := os.WriteFile(path, []byte(rules), 0o600)
		if err != nil || shellguard.Refusal(path, text) == "" && !json.Valid([]byte(rules)) {
			t.Fatal("check command list", err)
		}

		if shellguard.Refusal(list, "make; "+text) == "" {
			t.Fatal("allowed make")
		}
	})
}
