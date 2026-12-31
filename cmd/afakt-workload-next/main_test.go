// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// A supervisor that nobody installed holds no version, and starts as before.
func TestVersion(t *testing.T) {
	t.Parallel()

	var out, errs bytes.Buffer

	status := run(t.Context(), cli.Process{
		Args: []string{"--version"}, Stdin: nil, Stdout: &out, Stderr: &errs,
		LookupEnv: func(string) (string, bool) { return "", false }, Version: "v1.2.3",
	}, factory{serve: nil, status: nil, drivers: nil})
	if status != 0 || out.String() != "v1.2.3\n" || errs.Len() != 0 {
		t.Errorf("got %d, %q and %q", status, out.String(), errs.String())
	}
}
