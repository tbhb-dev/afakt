// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package devtool runs the programs that check the repository, such as Git and Bazel.
package devtool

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

	err = Run(ctx, out, out, "bazelisk",
		append([]string{"test", "--build_event_text_file=" + events.Name()}, args...)...)
	if err == nil {
		return "", nil
	}

	content, readErr := os.ReadFile(events.Name())

	return string(content), errors.Join(err, readErr)
}

// Run runs a program in the current folder.
func Run(ctx context.Context, stdout, stderr io.Writer, name string, args ...string) error {
	//nolint:gosec // Each argument reaches the program as it is, without a shell.
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = stdout, stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return nil
}
