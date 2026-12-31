// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package filestest makes the links that tests need, the way of the system that a
// test runs on.
package filestest

import (
	"os/exec"
	"testing"
)

// Link makes link lead to the folder target, as afaktup does: with a junction here,
// where a symbolic link needs a privilege.
func Link(tb testing.TB, link, target string) {
	tb.Helper()

	//nolint:gosec // Only tests call this, with folders of their own.
	command := exec.CommandContext(tb.Context(), "cmd", "/c", "mklink", "/J", link, target)

	said, err := command.CombinedOutput()
	if err != nil {
		tb.Fatalf("make a junction: %v: %s", err, said)
	}
}
