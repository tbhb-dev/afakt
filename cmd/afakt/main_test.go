// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"strings"
	"testing"
)

func TestUsage(t *testing.T) {
	t.Parallel()

	var out strings.Builder
	usage(&out)

	if got, want := out.String(), "afakt "+version+"\nUsage: afakt\n"; got != want {
		t.Fatalf("usage = %q, want %q", got, want)
	}
}
