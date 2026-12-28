// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package lintpackages is the lint-packages command. It prints the value of
// AFAKT_LINT_PACKAGES for a change.
package lintpackages

import (
	"cmp"
	"context"
	"fmt"
	"io"

	"go.tbhb.dev/afakt/internal/lintpackages"
)

const failed = 2

// Main prints the packages to check for the change from the commit in args to the
// working tree. It returns the exit status.
func Main(
	ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer,
) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, "usage: lint-packages BASE")

		return failed
	}

	// bazel run starts a program in its runfiles folder.
	dir := cmp.Or(getenv("BUILD_WORKSPACE_DIRECTORY"), ".")

	_, err := fmt.Fprintln(stdout, lintpackages.Select(ctx, dir, args[0], stderr))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "lint-packages:", err)

		return failed
	}

	return 0
}
