// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

const madeUp = "a-made-up-value"

func started(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()

	var out, errs bytes.Buffer

	status := run(t.Context(), cli.Process{
		Args: args, Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errs,
		LookupEnv: func(string) (string, bool) { return "", false }, Version: "v1.2.3",
	})

	return status, out.String(), errs.String()
}

func TestVersion(t *testing.T) {
	t.Parallel()

	status, out, errs := started(t, "", "--version")
	if status != 0 || out != "v1.2.3\n" || errs != "" {
		t.Errorf("got %d, %q and %q", status, out, errs)
	}
}

func TestWrongFlag(t *testing.T) {
	t.Parallel()

	status, out, errs := started(t, "", "--token="+madeUp)
	if status != 1 || out != "" || !strings.Contains(errs, "takes no argument") ||
		strings.Contains(errs, madeUp) {
		t.Errorf("got %d, %q and %q", status, out, errs)
	}
}

// A start fails with a reason, and writes no ready line. inherit_test.go has the case of a good handover.
func TestStartFails(t *testing.T) {
	t.Parallel()

	status, out, errs := started(t, "not a document")
	if status != 1 || out != "" || !strings.Contains(errs, "the handover isn't a valid document") {
		t.Errorf("got %d, %q and %q", status, out, errs)
	}
}
