// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package pr connects the pull request commands with Git and Bazel.
package pr

import (
	"context"
	"io"

	"go.tbhb.dev/afakt/internal/adapter/outbound/devtool"
)

// Run returns what runs a program for af pr check.
func Run() func(ctx context.Context, stdout, stderr io.Writer, name string, args ...string) error {
	return devtool.Run
}

// Tests returns what runs Bazel's tests for af pr check.
func Tests() func(ctx context.Context, out io.Writer, args ...string) (string, error) {
	return devtool.Test
}
