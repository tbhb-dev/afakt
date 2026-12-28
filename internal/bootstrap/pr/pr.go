// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package pr connects the pull request commands with Bazel.
package pr

import (
	"context"
	"io"

	"go.tbhb.dev/afakt/internal/adapter/outbound/bazel"
)

// Tests returns what runs Bazel's tests for af pr check.
func Tests() func(ctx context.Context, out io.Writer, args ...string) (string, error) {
	return bazel.Test
}
