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

func read(t *testing.T, name string, value any) {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil || json.Unmarshal(data, value) != nil {
		t.Fatal("read test data", err)
	}
}

func TestCommands(t *testing.T) {
	t.Parallel()

	var list json.RawMessage

	read(t, "commands.json", &list)

	// The first file has the examples of the design, each with its own list.
	for file, count := range map[string]int{"examples.json": 40, "cases.json": 51, "nested.json": 77} {
		var cases []struct {
			Command string          `json:"command"`
			List    json.RawMessage `json:"list"`
			Allowed bool            `json:"allowed"`
			Needs   string          `json:"needs"`
		}

		read(t, file, &cases)

		if len(cases) != count {
			t.Fatalf("%s has %d cases", file, len(cases))
		}

		for _, item := range cases {
			if item.List == nil {
				item.List = list
			}

			refused, err := shellguard.Refused(string(item.List), item.Command)
			if err != nil || (refused == "") != (item.Allowed && item.Needs == "") {
				t.Errorf("%q: unexpected refusal %q, %v", item.Command, refused, err)
			}
		}
	}
}

func TestLists(t *testing.T) {
	t.Parallel()

	var lists []struct {
		List  string `json:"list"`
		Valid bool   `json:"valid"`
	}

	read(t, "lists.json", &lists)

	for _, item := range lists {
		_, err := shellguard.Refused(item.List, "")
		if (err == nil) != item.Valid {
			t.Errorf("%.60q: want valid %t, got %v", item.List, item.Valid, err)
		}
	}
}

func FuzzCommands(f *testing.F) {
	f.Fuzz(func(t *testing.T, text, list string) {
		_, err := shellguard.Refused(list, text)
		if err == nil && !json.Valid([]byte(list)) {
			t.Fatal("took a broken list")
		}

		refused, err := shellguard.Refused(`[{"command":"cat"}]`, "make; "+text)
		if err != nil || refused == "" {
			t.Fatal("allowed make", err)
		}
	})
}
