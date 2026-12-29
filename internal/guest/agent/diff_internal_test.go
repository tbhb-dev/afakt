// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package agent

import (
	"encoding/json/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// The answer names as many folders as fit into one message, in their order.
func TestFolders(t *testing.T) {
	t.Parallel()

	many := make([]string, 300)
	for i := range many {
		many[i] = strconv.Itoa(i)
	}

	long := slices.Repeat([]string{strings.Repeat("x", 5000)}, 20)
	control := slices.Repeat([]string{strings.Repeat("\x01", 1000)}, 20)

	for name, test := range map[string]struct{ names, want []string }{
		"none":           {nil, []string{}},
		"not UTF-8":      {[]string{"a\xff", "é"}, []string{"a�", "é"}},
		"too many":       {many, many[:256]},
		"long":           {long, slices.Repeat([]string{strings.Repeat("x", 4096)}, 11)},
		"escaped":        {control, control[:8]},
		"half character": {[]string{strings.Repeat("x", 4095) + "é"}, []string{strings.Repeat("x", 4095) + "�"}},
	} {
		got := folders(test.names)
		if !slices.Equal(got, test.want) || got == nil {
			t.Errorf("%s: %d folders, want %d", name, len(got), len(test.want))
		}

		data, err := json.Marshal(got)
		if err != nil || len(data) > maxFolderBytes+2 || !utf8.Valid(data) {
			t.Errorf("%s: %d bytes, %v", name, len(data), err)
		}
	}
}
