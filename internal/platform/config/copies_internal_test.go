// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

// config has its own copies of two checks, because it imports no module.
func TestValidWorkerName(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]bool{
		"a": true, "alpha-2": true, strings.Repeat("a", 63): true,
		"": false, strings.Repeat("a", 64): false, "Alpha": false, "2a": false,
		"-a": false, "a_b": false, "a b": false, "a\n": false,
	} {
		if got := validWorkerName(name); got != want {
			t.Errorf("validWorkerName(%q) = %t", name, got)
		}
	}
}

func TestParseBytes(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		value string
		want  int64
		err   error
	}{
		{"0B", 0, nil},
		{"7B", 7, nil},
		{"3KiB", 3 << 10, nil},
		{"3MiB", 3 << 20, nil},
		{"3GiB", 3 << 30, nil},
		{"3TiB", 3 << 40, nil},
		{"8388607TiB", 8388607 << 40, nil},
		{"8388608TiB", 0, strconv.ErrRange},
		{"9223372036854775807B", 9223372036854775807, nil},
		{"9223372036854775808B", 0, strconv.ErrRange},
		{"1.5GiB", 0, strconv.ErrSyntax},
		{"-1B", 0, strconv.ErrSyntax},
		{"1 GiB", 0, strconv.ErrSyntax},
	} {
		got, err := parseBytes(test.value)
		if got != test.want || !errors.Is(err, test.err) {
			t.Errorf("parseBytes(%q) = %d, %v", test.value, got, err)
		}
	}
}
