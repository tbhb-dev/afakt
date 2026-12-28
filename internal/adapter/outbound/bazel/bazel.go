// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package bazel runs Bazel and reads the events that it writes.
package bazel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// Test runs bazelisk test, and returns its events if it fails. It asks for them as
// text: a caller may want them as JSON, and Bazel writes only the last file that it's
// asked for in one form.
func Test(ctx context.Context, out io.Writer, args ...string) (string, error) {
	events, err := os.CreateTemp("", "bazel-events-*")
	if err != nil {
		return "", fmt.Errorf("create the events file: %w", err)
	}

	defer func() { _ = errors.Join(events.Close(), os.Remove(events.Name())) }()

	//nolint:gosec // Each argument reaches Bazel as it is, without a shell.
	cmd := exec.CommandContext(ctx, "bazelisk",
		append([]string{"test", "--build_event_text_file=" + events.Name()}, args...)...)
	cmd.Stdout, cmd.Stderr = out, out

	err = cmd.Run()
	if err == nil {
		return "", nil
	}

	content, readErr := os.ReadFile(events.Name())

	return string(content), errors.Join(fmt.Errorf("bazelisk: %w", err), readErr)
}
